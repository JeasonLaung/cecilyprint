"""Deploy native releases using the official Baota Supervisor plugin and host Nginx."""
from datetime import datetime
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import tarfile
import time

from baota_supervisor import BaotaSupervisor
from common import load_config, query, read_env, write_env


def replace_link(path, target):
    if path.exists() and not path.is_symlink():
        raise RuntimeError('Refusing to replace a physical directory: ' + str(path))
    temporary = path.with_name(path.name + '.native-next')
    temporary.unlink(missing_ok=True)
    if target is None:
        path.unlink(missing_ok=True)
    else:
        temporary.symlink_to(target)
        temporary.replace(path)


def unpack_release(incoming, releases):
    archive = incoming / 'release.tar.gz'
    checksum = (incoming / 'release.sha256').read_text().strip()
    if hashlib.sha256(archive.read_bytes()).hexdigest() != checksum:
        raise RuntimeError('Native archive checksum mismatch')
    stage = releases / ('native-incoming-' + datetime.now().strftime('%Y%m%d%H%M%S%f'))
    stage.mkdir()
    stage.chmod(0o755)
    with tarfile.open(archive) as bundle:
        for member in bundle.getmembers():
            if member.name.startswith('/') or '..' in Path(member.name).parts or not (member.isdir() or member.isfile()):
                raise ValueError('Unsafe native artifact member')
        if hasattr(tarfile, 'data_filter'):
            bundle.extractall(stage, filter='data')
        else:
            bundle.extractall(stage)
    manifest = json.loads((stage / 'manifest.json').read_text())
    if not re.fullmatch('[a-f0-9]{40}', manifest['commit']) or manifest['platform'] != 'linux/amd64':
        raise ValueError('Invalid native release metadata')
    for name, expected in manifest['files'].items():
        if Path(name).is_absolute() or '..' in Path(name).parts:
            raise ValueError('Unsafe manifest path')
        if hashlib.sha256((stage / name).read_bytes()).hexdigest() != expected:
            raise RuntimeError('Native artifact checksum mismatch: ' + name)
    # data_filter intentionally drops directory modes. The installer uses a
    # private umask, but Nginx workers must traverse the published static tree.
    for directory in stage.rglob('*'):
        if directory.is_dir():
            directory.chmod(0o755)
    for asset in (stage / 'admin-dist').rglob('*'):
        if asset.is_file():
            asset.chmod(0o644)
    binary = stage / 'server'
    header = binary.read_bytes()[:20]
    if header[:6] != b'\x7fELF\x02\x01' or header[18:20] != b'\x3e\x00':
        raise ValueError('Expected a Linux amd64 executable: server')
    binary.chmod(0o755)
    if not (stage / 'admin-dist/index.html').is_file():
        raise RuntimeError('Missing admin build')
    if not all((stage / name).is_file() for name in ('native_run.py', 'common.py')):
        raise RuntimeError('Missing native configuration launcher')
    release = releases / ('native-' + manifest['commit'] + '-' + datetime.now().strftime('%Y%m%d%H%M%S%f'))
    stage.rename(release)
    return release


def legacy_container(root):
    if not shutil.which('docker'):
        return None
    name = root.name + '-app-1'
    result = subprocess.run(['docker', 'inspect', name], capture_output=True, text=True)
    if result.returncode:
        return None
    info = json.loads(result.stdout)[0]
    if not info['State']['Running']:
        return None
    labels = info['Config'].get('Labels') or {}
    if labels.get('com.docker.compose.project.working_dir') != str(root):
        raise RuntimeError('Existing container is not owned by this deployment directory: ' + name)
    return {'name': name, 'restart': info['HostConfig']['RestartPolicy']}


def restore_container(legacy):
    policy = legacy['restart']['Name'] or 'no'
    if policy == 'on-failure' and legacy['restart'].get('MaximumRetryCount'):
        policy += ':' + str(legacy['restart']['MaximumRetryCount'])
    subprocess.run(['docker', 'update', '--restart=' + policy, legacy['name']], check=True)
    subprocess.run(['docker', 'start', legacy['name']], check=True)


def check_url(url, resolve=None):
    command = ['curl', '--noproxy', '*', '--silent', '--show-error', '--max-time', '15', '--output', '/dev/null', '--write-out', '%{http_code}']
    if resolve:
        command += ['--resolve', resolve]
    response = subprocess.check_output(command + [url], text=True)
    if response != '200':
        raise RuntimeError('Health check failed: ' + url + ': HTTP ' + response)


def wait_for_api(config):
    for attempt in range(30):
        try:
            check_url('http://127.0.0.1:' + str(config['app_port']) + '/health')
            return
        except (RuntimeError, subprocess.CalledProcessError):
            if attempt == 29:
                raise
            time.sleep(2)


def deploy(config, incoming):
    root = Path(config['root'])
    if config['mode'] != 'baota' or config['runtime'] != 'native':
        raise ValueError('Native deployment requires Baota mode')
    if config['frontend_mode'] != 'cloudflare':
        raise ValueError('Starpleats serves the Astro storefront from Cloudflare Pages; frontend_mode must be cloudflare')
    if os.uname().machine not in ('x86_64', 'amd64'):
        raise RuntimeError('This native artifact targets Linux amd64')
    supervisor = BaotaSupervisor(root)
    supervisor.preflight()
    # Existing production configuration is authoritative. DEPLOY_ENV bootstraps
    # new hosts; an old CI secret must not replace working database/JWT keys.
    env_source = root / 'backend.env' if (root / 'backend.env').exists() else incoming / 'backend.env'
    env = read_env(env_source)
    if not all(env.get(k) for k in ('MYSQL_DSN', 'JWT_SECRET', 'APP_ENCRYPTION_KEY')):
        raise ValueError('DEPLOY_ENV requires MYSQL_DSN, JWT_SECRET and APP_ENCRYPTION_KEY')
    if len(env['APP_ENCRYPTION_KEY'].encode()) != 32 or len(env['JWT_SECRET']) < 16 or env['JWT_SECRET'] == 'change-me':
        raise ValueError('Invalid JWT/encryption keys; preserve existing production secrets')
    for name in ('current', 'data/admin'):
        path = root / name
        if path.exists() and not path.is_symlink():
            raise RuntimeError('Migrate physical directory before native deployment: ' + str(path))
    legacy = legacy_container(root)
    if not legacy and not supervisor.ini.exists():
        with socket.socket() as sock:
            if sock.connect_ex(('127.0.0.1', config['app_port'])) == 0:
                raise RuntimeError('API port belongs to an unmanaged service; resolve before deploying')
    if config['provision_host_services']:
        from host_services import provision
        provision(config, env)
    query(env, 'SELECT 1')
    if query(env, 'SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()') == '0':
        raise RuntimeError('Application database is empty; import the existing schema/data before deploying')
    releases = root / 'data/releases'
    releases.mkdir(parents=True, exist_ok=True)
    releases.chmod(0o755)
    release = unpack_release(incoming, releases)
    backup = root / 'backups' / ('native-deploy-' + datetime.now().strftime('%Y%m%d%H%M%S%f'))
    backup.mkdir(parents=True, mode=0o700)
    links = {name: os.readlink(root / name) if (root / name).is_symlink() else None for name in ('current', 'data/admin')}
    files = {name: (root / name).read_bytes() if (root / name).is_file() else None for name in ('backend.env', 'native.env', 'config.json', '.current-native')}
    snapshot = supervisor.snapshot()
    (backup / 'supervisor.json').write_text(json.dumps(snapshot))
    (backup / 'links.json').write_text(json.dumps(links))
    (backup / 'legacy.json').write_text(json.dumps(legacy))
    for name, content in files.items():
        if content is not None:
            (backup / name).write_bytes(content)
    runtime = env | {'APP_ENV': 'production', 'APP_PORT': str(config['app_port']),
                     'BUILD_RELEASE_DIR': str(releases),
                     'FILE_PICKER_ROOT': str(root / 'data/uploads'),
                     'MAIL_ARCHIVE_DIR': str(root / 'data/mail-archive')}
    for name in ('uploads', 'mail-archive'):
        (root / 'data' / name).mkdir(exist_ok=True)
    stopped_legacy = supervisor_changed = False
    certs = {}
    try:
        tls_file = incoming / 'tls-bundle.json'
        if tls_file.exists():
            allowed = {config[k] for k in ('site_domain', 'www_domain', 'admin_domain', 'api_domain')}
            for domain, pair in json.loads(tls_file.read_text()).items():
                if domain not in allowed:
                    raise ValueError('Unexpected hostname in TLS bundle')
                directory = Path('/www/server/panel/vhost/cert') / domain
                directory.mkdir(parents=True, exist_ok=True)
                for field, filename in (('fullchain', 'fullchain.pem'), ('privkey', 'privkey.pem')):
                    path = directory / filename
                    certs[path] = path.read_bytes() if path.exists() else None
                    if certs[path] is not None:
                        (backup / (domain + '-' + filename)).write_bytes(certs[path])
                    path.write_text(pair[field]); path.chmod(0o600)
        write_env(root / 'backend.env', env)
        write_env(root / 'native.env', runtime)
        (root / 'config.json').write_text(json.dumps(config, indent=2))
        if legacy:
            # Only the matching project's app container is touched. Keep it for rollback.
            stopped_legacy = True
            subprocess.run(['docker', 'update', '--restart=no', legacy['name']], check=True)
            subprocess.run(['docker', 'stop', '--time', '30', legacy['name']], check=True)
        replace_link(root / 'current', str(release))
        supervisor_changed = True
        supervisor.publish()
        wait_for_api(config)
        replace_link(root / 'data/admin', str(release / 'admin-dist'))
        from baota import publish
        def verify_origin():
            time.sleep(1)
            check_url('http://127.0.0.1:' + str(config['app_port']) + '/api/public/site')
            for role in ('api', 'admin'):
                domain = config[role + '_domain']
                path = '/health' if role == 'api' else '/'
                port = 443 if config['tls'] else 80
                check_url(('https' if config['tls'] else 'http') + '://' + domain + path, domain + ':' + str(port) + ':127.0.0.1')
            (root / '.current-native').write_text(str(release) + '\n')
        publish(config, verify_origin)
        print('Native deployment verified:', release, '\nSupervisor:', supervisor.name, '\nRollback backup:', backup, flush=True)
    except BaseException:
        if supervisor_changed:
            supervisor.command('stop', supervisor.name + ':*', check=False)
        for name, target in links.items():
            replace_link(root / name, target)
        for name, content in files.items():
            path = root / name
            if content is None:
                path.unlink(missing_ok=True)
            else:
                path.write_bytes(content); path.chmod(0o600)
        for path, content in certs.items():
            if content is None:
                path.unlink(missing_ok=True)
            else:
                path.write_bytes(content); path.chmod(0o600)
        try:
            if supervisor_changed:
                supervisor.restore(snapshot)
        finally:
            if stopped_legacy:
                restore_container(legacy)
        if links['current'] or stopped_legacy:
            wait_for_api(config)
        raise


def main():
    os.umask(0o077)
    incoming = Path(__file__).resolve().parent
    config = load_config(incoming / 'config.json')
    root = Path(config['root'])
    if not root.parent.exists():
        root.parent.mkdir(parents=True)
        root.parent.chmod(0o755)
    (root / 'data').mkdir(parents=True, exist_ok=True)
    root.chmod(0o755)
    (root / 'data').chmod(0o755)
    with (root / 'data/.deploy.lock').open('a') as lock:
        fcntl.flock(lock.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)
        deploy(config, incoming)


if __name__ == '__main__':
    main()
