"""Upload native artifacts over the prod SSH connection; no Docker registry involved."""
import argparse
import base64
import json
import os
from pathlib import Path
import shutil
import tempfile

from common import action_settings, load_config
from remote import connection, remote, stage


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--artifacts', default='native-release')
    parser.add_argument('--dns-only', action='store_true')
    args = parser.parse_args()
    os.umask(0o077)
    work = Path(tempfile.mkdtemp(prefix='starpleats-native-'))
    ssh = auth = incoming = None
    try:
        for file in Path(__file__).parent.iterdir():
            if file.is_file() and file.suffix == '.py' and file.name not in ('remote.py', 'remote_native.py'):
                shutil.copy2(file, work / file.name)
        shutil.copytree(Path(__file__).parent / 'vhost', work / 'vhost')
        settings = action_settings() | {'runtime': 'native'}
        (work / 'config.json').write_text(json.dumps(settings))
        config = load_config(work / 'config.json')
        if config['mode'] != 'baota':
            raise ValueError('Native deployment uses the official Baota Supervisor plugin; set DEPLOY_MODE=baota')
        if args.dns_only:
            from dns import cutover
            cutover(config | {'manage_dns': True})
            return
        for name in ('release.tar.gz', 'release.sha256'):
            shutil.copy2(Path(args.artifacts) / name, work / name)
        if os.environ.get('DEPLOY_ENV'):
            (work / 'backend.env').write_text(os.environ['DEPLOY_ENV'])
        if os.environ.get('DEPLOY_TLS_BUNDLE'):
            (work / 'tls-bundle.json').write_bytes(base64.b64decode(os.environ['DEPLOY_TLS_BUNDLE'], validate=True))
        ssh, auth = connection()
        incoming = stage(ssh, work)
        # The official plugin uses the panel Python runtime. Do not bootstrap Docker.
        remote(ssh, '/www/server/panel/pyenv/bin/python ' + incoming + '/native_install.py')
        from dns import cutover
        cutover(config)
    finally:
        if ssh and incoming:
            remote(ssh, 'rm -rf -- ' + incoming)
        shutil.rmtree(work, ignore_errors=True)
        if auth:
            shutil.rmtree(auth, ignore_errors=True)


if __name__ == '__main__':
    main()
