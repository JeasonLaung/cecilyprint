from pathlib import Path
import sqlite3
from contextlib import closing
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import baota
from common import DEFAULTS


class BaotaTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        panel = self.root / 'panel'
        (panel / 'data/db').mkdir(parents=True)
        (panel / 'vhost/nginx').mkdir(parents=True)
        self.db = panel / 'data/db/site.db'
        with closing(sqlite3.connect(self.db)) as conn:
            conn.execute('CREATE TABLE sites (id INTEGER PRIMARY KEY, name TEXT, path TEXT, status TEXT, "index" TEXT, ps TEXT, addtime TEXT, project_type TEXT)')
            conn.execute('CREATE TABLE domain (id INTEGER PRIMARY KEY, pid INTEGER, name TEXT, port INTEGER, addtime TEXT)')
            conn.commit()
        self.config = DEFAULTS | {'root': str(self.root / 'app'), 'tls': False, 'runtime': 'native'}
        for name, value in [('PANEL', panel), ('WWW_ROOT', self.root / 'www'), ('ACME_ROOT', self.root / 'acme')]:
            patcher = patch.object(baota, name, value)
            patcher.start()
            self.addCleanup(patcher.stop)
        self.conf = panel / 'vhost/nginx/www.starpleats.com.conf'
        release = Path(self.config['root']) / 'data/releases/admin-one'
        release.mkdir(parents=True)
        (release / 'index.html').write_text('admin')
        (Path(self.config['root']) / 'data/admin').symlink_to(release)

    def test_registers_pages_mode_vhosts_idempotently(self):
        with patch.object(baota.subprocess, 'run'):
            baota.publish(self.config)
            baota.publish(self.config)
        with closing(sqlite3.connect(self.db)) as conn:
            self.assertEqual(conn.execute('SELECT COUNT(*) FROM sites').fetchone()[0], 3)
            self.assertEqual(conn.execute('SELECT COUNT(*) FROM domain').fetchone()[0], 3)
            self.assertEqual(conn.execute('SELECT path FROM sites WHERE name=?', (self.config['admin_domain'],)).fetchone()[0],
                             str(Path(self.config['root']) / 'data/admin'))
        # The storefront hostname is owned by Cloudflare Pages; the origin must not serve it.
        self.assertIn('return 404;', self.conf.read_text())
        admin = self.conf.with_name('admin.starpleats.com.conf').read_text()
        self.assertIn('try_files $uri $uri/ /index.html;', admin)
        self.assertIn('location /api/', admin)
        self.assertIn('proxy_pass http://127.0.0.1:17791;', admin)
        self.assertIn('proxy_set_header X-Forwarded-For $remote_addr;', admin)
        api = self.conf.with_name('api.starpleats.com.conf').read_text()
        self.assertIn('proxy_pass http://127.0.0.1:17791;', api)

    def test_separate_www_domain_gets_its_own_pages_origin(self):
        config = self.config | {'www_domain': 'starpleats.com'}
        with patch.object(baota.subprocess, 'run'):
            baota.publish(config)
        self.assertEqual(len(list((self.conf.parent).glob('*.conf'))), 4)
        self.assertIn('return 404;', self.conf.with_name('starpleats.com.conf').read_text())

    def test_invalid_nginx_restores_files_and_site_records(self):
        self.conf.write_text('# existing configuration\n')
        checks = 0
        def run(command, **kwargs):
            nonlocal checks
            if '-t' in command:
                checks += 1
                if checks == 2:
                    raise subprocess.CalledProcessError(1, command)
        with patch.object(baota.subprocess, 'run', side_effect=run):
            with self.assertRaises(subprocess.CalledProcessError):
                baota.publish(self.config)
        self.assertEqual(self.conf.read_text(), '# existing configuration\n')
        with closing(sqlite3.connect(self.db)) as conn:
            self.assertEqual(conn.execute('SELECT COUNT(*) FROM sites').fetchone()[0], 0)
        self.assertFalse(self.conf.with_name('admin.starpleats.com.conf').exists())

    def test_native_health_failure_restores_vhosts_and_panel_records(self):
        admin = self.conf.with_name('admin.starpleats.com.conf')
        admin.write_text('# original admin')
        def failed_check():
            raise RuntimeError('health failed')
        with patch.object(baota.subprocess, 'run'), self.assertRaisesRegex(RuntimeError, 'health failed'):
            baota.publish(self.config, failed_check)
        self.assertEqual(admin.read_text(), '# original admin')
        with closing(sqlite3.connect(self.db)) as conn:
            self.assertEqual(conn.execute('SELECT COUNT(*) FROM sites').fetchone()[0], 0)

    def test_missing_admin_release_blocks_publication(self):
        (Path(self.config['root']) / 'data/admin').unlink()
        with patch.object(baota.subprocess, 'run'), self.assertRaisesRegex(RuntimeError, 'Native static release not ready'):
            baota.publish(self.config)

    def test_server_frontend_mode_is_refused(self):
        with patch.object(baota.subprocess, 'run'), self.assertRaisesRegex(ValueError, 'Cloudflare Pages'):
            baota.publish(self.config | {'frontend_mode': 'server'})


if __name__ == '__main__':
    unittest.main()
