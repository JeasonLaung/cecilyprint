import os
from pathlib import Path
import shutil
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from remote import connection


class ConnectionTests(unittest.TestCase):
    def test_deployment_and_migration_share_credentials(self):
        settings = {'DEPLOY_HOST': 'target.example.com', 'DEPLOY_USER': 'operator',
                    'DEPLOY_PORT': '2222', 'DEPLOY_SSH_KEY': 'test-key',
                    'DEPLOY_KNOWN_HOSTS': 'target-key\nsource-key'}
        with patch.dict(os.environ, settings, clear=True):
            for host, destination in ((None, 'target.example.com'), ('source.example.com', 'source.example.com')):
                with self.subTest(host=host):
                    command, directory = connection(host)
                    self.addCleanup(shutil.rmtree, directory)
                    self.assertEqual(command[-1], 'operator@' + destination)
                    self.assertEqual(command[command.index('-p') + 1], '2222')
                    self.assertEqual((directory / 'key').read_text(), 'test-key\n')
                    self.assertEqual((directory / 'known_hosts').read_text(), 'target-key\nsource-key\n')
                    self.assertIn('StrictHostKeyChecking=yes', command)

    def test_source_host_cannot_inject_ssh_options(self):
        with patch.dict(os.environ, {'DEPLOY_USER': 'root', 'DEPLOY_PORT': '22'}, clear=True):
            with self.assertRaises(ValueError):
                connection('source.example.com -o StrictHostKeyChecking=no')


if __name__ == '__main__':
    unittest.main()
