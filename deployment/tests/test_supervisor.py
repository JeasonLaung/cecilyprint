import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import baota_supervisor as module


class SupervisorTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.plugin = self.root / 'plugin'
        (self.plugin / 'profile').mkdir(parents=True)
        (self.plugin / 'supervisor_main.py').touch()
        self.conf = self.root / 'supervisord.conf'
        self.conf.write_text('[include]\nfiles = ' + str(self.plugin / 'profile/*.ini') + '\n')
        self.ctl = self.root / 'supervisorctl'
        self.ctl.touch()
        for name, value in [('PLUGIN', self.plugin), ('CONF', self.conf), ('PANEL_CTL', self.ctl)]:
            patcher = patch.object(module, name, value); patcher.start(); self.addCleanup(patcher.stop)
        self.service = module.BaotaSupervisor(self.root / 'starpleats')
        self.calls = []
        def run(command, **kwargs):
            self.calls.append(command)
            text = '1234' if command[-1] == 'pid' else 'starpleats-api_00 RUNNING pid 55'
            return subprocess.CompletedProcess(command, 0, text, '')
        patcher = patch.object(module.subprocess, 'run', side_effect=run)
        patcher.start(); self.addCleanup(patcher.stop)

    def test_adds_official_panel_visible_process_and_restarts_updates(self):
        self.service.preflight()
        self.service.registry.write_text(json.dumps([{'program': 'another-app'}]))
        self.service.publish()
        self.service.preflight()
        text = self.service.ini.read_text()
        self.assertIn('process_name=%(program_name)s_%(process_num)02d', text)
        self.assertIn('autorestart=true', text)
        self.assertIn('stopasgroup=true', text)
        self.assertIn('stdout_logfile_maxbytes=20MB', text)
        records = json.loads(self.service.registry.read_text())
        self.assertEqual([r['program'] for r in records], ['another-app', 'starpleats-api'])
        self.calls.clear()
        self.service.publish()
        self.assertTrue(any(c[-2:] == ['restart', 'starpleats-api:*'] for c in self.calls))
        self.assertTrue(all('reload' not in c for c in self.calls))
        self.assertEqual(len(json.loads(self.service.registry.read_text())), 2)

    def test_rollback_retains_unrelated_panel_changes(self):
        snapshot = self.service.snapshot()
        self.service.publish()
        records = json.loads(self.service.registry.read_text())
        records.append({'program': 'new-other-app'})
        self.service.registry.write_text(json.dumps(records))
        self.service.restore(snapshot)
        self.assertFalse(self.service.ini.exists())
        self.assertEqual(json.loads(self.service.registry.read_text()), [{'program': 'new-other-app'}])

    def test_refuses_unmanaged_process_and_missing_plugin(self):
        self.service.ini.write_text('[program:starpleats-api]\ncommand=/different/server\n')
        with self.assertRaisesRegex(RuntimeError, 'different application'):
            self.service.preflight()
        (self.plugin / 'supervisor_main.py').unlink()
        with self.assertRaisesRegex(RuntimeError, 'official Supervisor'):
            self.service.preflight()


if __name__ == '__main__':
    unittest.main()
