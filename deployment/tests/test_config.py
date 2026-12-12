import json
from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from common import action_settings, load_config, mysql_settings, read_env, write_env


class ConfigTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.path = Path(self.directory.name) / 'config.json'

    def config(self, data):
        self.path.write_text(json.dumps(data))
        return load_config(self.path)

    def test_defaults_and_server_change(self):
        self.assertEqual(self.config({})['root'], '/www/app/starpleats')
        self.assertEqual(self.config({})['runtime'], 'native')
        self.assertEqual(self.config({})['frontend_mode'], 'cloudflare')
        self.assertEqual(self.config({})['www_domain'], self.config({})['site_domain'])
        self.assertEqual(self.config({'runtime': 'docker'})['runtime'], 'docker')
        self.assertEqual(self.config({'root': '/www/app/another-project'})['root'], '/www/app/another-project')

    def test_action_variables(self):
        settings = action_settings({'DEPLOY_MODE': 'baota', 'DEPLOY_PATH': '/www/app/starpleats',
                                    'DEPLOY_WWW_DOMAIN': 'starpleats.com', 'DEPLOY_APP_PORT': '17792', 'DEPLOY_MANAGE_DNS': 'false'})
        config = self.config(settings)
        self.assertEqual(config['www_domain'], 'starpleats.com')
        self.assertEqual(config['app_port'], 17792)
        self.assertTrue(config['provision_host_services'])
        self.assertFalse(config['manage_dns'])
        self.assertFalse(action_settings({'DEPLOY_MODE': 'external'})['provision_host_services'])
        with self.assertRaises(ValueError):
            action_settings({'DEPLOY_MANAGE_DNS': 'yes'})

    def test_rejects_unsafe_paths_domains_and_ports(self):
        for data in ({'root': '/'}, {'root': '/opt/../etc'}, {'root': '/opt'}, {'root': '/www/app'},
                     {'site_domain': 'example.com; include /tmp/*'}, {'admin_domain': 'www.starpleats.com'},
                     {'www_domain': 'admin.starpleats.com'}, {'app_port': 18081},
                     {'tls': 'false'}, {'frontend_mode': 'unknown'}, {'runtime': 'unknown'}):
            with self.subTest(data=data), self.assertRaises(ValueError):
                self.config(data)

    def test_env_password_is_not_interpolated(self):
        path = self.path.with_name('backend.env')
        values = {'MYSQL_DSN': 'user:pass$dollar@tcp(127.0.0.1:3306)/starpleats?parseTime=True',
                  'JWT_SECRET': 'keep-existing-secret'}
        write_env(path, values)
        self.assertIn("MYSQL_DSN='", path.read_text())
        self.assertEqual(read_env(path), values)
        self.assertEqual(mysql_settings(values)[-1], 'starpleats')


if __name__ == '__main__':
    unittest.main()
