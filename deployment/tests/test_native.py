import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import native_install as native
import native_run
from common import DEFAULTS, read_env, write_env


class FakeSupervisor:
    def __init__(self, root):
        self.name = 'starpleats-api'
        self.ini = root / 'supervisor.ini'
        self.published = False
        self.restored = False

    def preflight(self):
        pass

    def snapshot(self):
        return {'ini': self.ini.read_text() if self.ini.exists() else None, 'record': []}

    def publish(self):
        self.published = True
        self.ini.write_text('new supervisor')

    def command(self, *args, **kwargs):
        return subprocess.CompletedProcess(args, 0, '', '')

    def restore(self, snapshot):
        self.restored = True
        if snapshot['ini'] is None:
            self.ini.unlink(missing_ok=True)
        else:
            self.ini.write_text(snapshot['ini'])


class NativeTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(); self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.root = self.base / 'starpleats'
        (self.root / 'data/releases').mkdir(parents=True)
        self.incoming = self.base / 'incoming'; self.incoming.mkdir()
        self.config = DEFAULTS | {'root': str(self.root), 'frontend_mode': 'cloudflare', 'provision_host_services': False, 'tls': False}
        self.old_env = {'MYSQL_DSN': 'app:private-password@tcp(127.0.0.1:3306)/starpleats', 'REDIS_ADDR': '127.0.0.1:6379',
                        'JWT_SECRET': 'preserve-production-jwt-secret', 'APP_ENCRYPTION_KEY': 'a' * 32}
        write_env(self.root / 'backend.env', self.old_env)
        self.old = self.root / 'data/releases/old'; self.old.mkdir()
        (self.old / 'admin-dist').mkdir(); (self.old / 'admin-dist/index.html').write_text('old admin')
        (self.root / 'current').symlink_to(self.old)
        (self.root / 'data/admin').symlink_to(self.old / 'admin-dist')
        self.supervisor = FakeSupervisor(self.root)
        self.supervisor.ini.write_text('old supervisor')
        self.payload()
        patches = [patch.object(native.os, 'uname', return_value=os.uname_result(('Linux', 'test', '6', 'build', 'x86_64'))),
                   patch.object(native, 'BaotaSupervisor', return_value=self.supervisor),
                   patch.object(native, 'legacy_container', return_value=None),
                   patch.object(native, 'query', return_value='1'),
                   patch.object(native, 'wait_for_api'), patch.object(native, 'check_url'),
                   patch.object(native.time, 'sleep'), patch.object(native.subprocess, 'run', return_value=subprocess.CompletedProcess([], 0)),
                   patch('baota.publish', side_effect=lambda config, verify: verify())]
        for p in patches:
            p.start(); self.addCleanup(p.stop)

    def payload(self):
        payload = self.base / 'payload'; payload.mkdir()
        binary = b'\x7fELF\x02\x01' + b'\0' * 12 + b'\x3e\x00'
        (payload / 'server').write_bytes(binary)
        (payload / 'admin-dist').mkdir()
        (payload / 'admin-dist/index.html').write_text('new admin')
        for name in ('native_run.py', 'common.py'):
            (payload / name).write_text('# launcher fixture')
        files = {str(p.relative_to(payload)): hashlib.sha256(p.read_bytes()).hexdigest() for p in payload.rglob('*') if p.is_file()}
        (payload / 'manifest.json').write_text(json.dumps({'commit': 'a' * 40, 'platform': 'linux/amd64', 'files': files}))
        with tarfile.open(self.incoming / 'release.tar.gz', 'w:gz') as archive:
            for p in payload.iterdir():
                archive.add(p, arcname=p.name)
        (self.incoming / 'release.sha256').write_text(hashlib.sha256((self.incoming / 'release.tar.gz').read_bytes()).hexdigest())

    def test_native_update_keeps_secrets_and_uses_host_paths(self):
        native.deploy(self.config, self.incoming)
        self.assertTrue(self.supervisor.published)
        self.assertNotEqual(os.readlink(self.root / 'current'), str(self.old))
        self.assertEqual((self.root / 'data/admin/index.html').read_text(), 'new admin')
        env = read_env(self.root / 'native.env')
        self.assertEqual(env['JWT_SECRET'], self.old_env['JWT_SECRET'])
        self.assertEqual(env['APP_PORT'], str(self.config['app_port']))
        self.assertEqual(env['FILE_PICKER_ROOT'], str(self.root / 'data/uploads'))
        self.assertEqual(read_env(self.root / 'backend.env'), self.old_env)
        self.assertEqual((self.root / 'current').resolve().stat().st_mode & 0o777, 0o755)
        self.assertTrue((self.root / '.current-native').is_file())

    def test_new_supervisor_source_is_created(self):
        self.supervisor.ini.unlink()
        with patch.object(native.socket, 'socket') as socket_mock:
            socket_mock.return_value.__enter__.return_value.connect_ex.return_value = 1
            native.deploy(self.config, self.incoming)
        self.assertTrue(self.supervisor.ini.is_file())

    def test_existing_host_configuration_wins_over_stale_ci_secret(self):
        write_env(self.incoming / 'backend.env', self.old_env | {'MYSQL_DSN': 'app:stale@tcp(127.0.0.1:3306)/starpleats', 'JWT_SECRET': 'stale-ci-jwt-secret'})
        native.deploy(self.config, self.incoming)
        self.assertEqual(read_env(self.root / 'backend.env'), self.old_env)
        self.assertEqual(read_env(self.root / 'native.env')['MYSQL_DSN'], self.old_env['MYSQL_DSN'])

    def test_new_host_bootstraps_configuration_from_ci(self):
        (self.root / 'backend.env').unlink()
        write_env(self.incoming / 'backend.env', self.old_env)
        native.deploy(self.config, self.incoming)
        self.assertEqual(read_env(self.root / 'backend.env'), self.old_env)

    def test_pages_deployment_skips_all_host_build_configuration(self):
        native.deploy(self.config, self.incoming)
        env = read_env(self.root / 'native.env')
        for key in ('NODE_PATH', 'NPM_PATH', 'BUILD_FRONTEND_DIR', 'BUILD_ASTRO_DIST', 'BUILD_ADMIN_DIR', 'BUILD_ADMIN_DIST', 'BUILD_API_BASE', 'BUILD_WORKER_SOCKET'):
            self.assertNotIn(key, env)
        self.assertTrue(self.supervisor.published)

    def test_server_frontend_mode_is_refused(self):
        with self.assertRaisesRegex(ValueError, 'Cloudflare Pages'):
            native.deploy(self.config | {'frontend_mode': 'server'}, self.incoming)
        self.assertFalse(self.supervisor.published)
        self.assertEqual(os.readlink(self.root / 'current'), str(self.old))

    def test_static_release_readable_under_private_install_umask(self):
        previous = os.umask(0o077)
        try:
            release = native.unpack_release(self.incoming, self.root / 'data/releases')
        finally:
            os.umask(previous)
        self.assertEqual((release / 'admin-dist').stat().st_mode & 0o777, 0o755)
        self.assertEqual((release / 'admin-dist/index.html').stat().st_mode & 0o777, 0o644)

    def test_launcher_preserves_special_characters_in_credentials(self):
        values = {'JWT_SECRET': "quotes' and \\\\slashes $DOLLAR ${LITERAL}"}
        write_env(self.root / 'native.env', values)
        with patch.object(native_run.sys, 'argv', ['native_run.py', str(self.root)]), patch.object(native_run.os, 'execve') as execute:
            native_run.main()
        binary, args, environment = execute.call_args.args
        self.assertEqual(binary, str(self.root / 'current/server'))
        self.assertEqual(args[-2:], ['--env', '/dev/null'])
        self.assertEqual(environment['JWT_SECRET'], values['JWT_SECRET'])

    def test_health_failure_rolls_back_binary_admin_config_and_supervisor(self):
        def reject(*args):
            raise RuntimeError('origin failed')
        with patch.object(native, 'check_url', side_effect=reject), self.assertRaisesRegex(RuntimeError, 'origin failed'):
            native.deploy(self.config, self.incoming)
        self.assertEqual(os.readlink(self.root / 'current'), str(self.old))
        self.assertEqual((self.root / 'data/admin/index.html').read_text(), 'old admin')
        self.assertEqual(self.supervisor.ini.read_text(), 'old supervisor')
        self.assertTrue(self.supervisor.restored)
        self.assertFalse((self.root / 'native.env').exists())
        self.assertFalse((self.root / '.current-native').exists())

    def test_docker_transition_restores_only_project_container_on_failure(self):
        legacy = {'name': 'starpleats-app-1', 'restart': {'Name': 'unless-stopped', 'MaximumRetryCount': 0}}
        calls = []
        def run(args, **kwargs):
            calls.append(args)
            return subprocess.CompletedProcess(args, 0)
        with patch.object(native, 'legacy_container', return_value=legacy), patch.object(native.subprocess, 'run', side_effect=run), patch('baota.publish', side_effect=RuntimeError('nginx invalid')), self.assertRaisesRegex(RuntimeError, 'nginx invalid'):
            native.deploy(self.config, self.incoming)
        self.assertIn(['docker', 'stop', '--time', '30', 'starpleats-app-1'], calls)
        self.assertIn(['docker', 'update', '--restart=unless-stopped', 'starpleats-app-1'], calls)
        self.assertIn(['docker', 'start', 'starpleats-app-1'], calls)

    def test_corrupt_artifact_fails_before_restarting_app(self):
        (self.incoming / 'release.sha256').write_text('bad checksum')
        with self.assertRaisesRegex(RuntimeError, 'checksum mismatch'):
            native.deploy(self.config, self.incoming)
        self.assertFalse(self.supervisor.published)
        self.assertEqual(os.readlink(self.root / 'current'), str(self.old))

    def test_physical_admin_directory_is_never_overwritten(self):
        (self.root / 'data/admin').unlink(); (self.root / 'data/admin').mkdir()
        with self.assertRaisesRegex(RuntimeError, 'physical directory'):
            native.deploy(self.config, self.incoming)
        self.assertFalse(self.supervisor.published)

    def test_invalid_production_keys_are_refused(self):
        write_env(self.root / 'backend.env', self.old_env | {'APP_ENCRYPTION_KEY': 'too-short'})
        with self.assertRaisesRegex(ValueError, 'JWT/encryption keys'):
            native.deploy(self.config, self.incoming)
        self.assertFalse(self.supervisor.published)


if __name__ == '__main__':
    unittest.main()
