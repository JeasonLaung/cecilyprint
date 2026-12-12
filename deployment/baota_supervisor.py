"""Manage one process using the installed official Baota Supervisor plugin layout."""
import configparser
import fnmatch
import json
from pathlib import Path
import shutil
import shlex
import subprocess

PLUGIN = Path('/www/server/panel/plugin/supervisor')
CONF = Path('/etc/supervisor/supervisord.conf')
PANEL_CTL = Path('/www/server/panel/pyenv/bin/supervisorctl')


def atomic_write(path, content, mode=0o600):
    temporary = path.with_name(path.name + '.starpleats-next')
    temporary.write_text(content)
    temporary.chmod(mode)
    temporary.replace(path)


class BaotaSupervisor:
    def __init__(self, root):
        self.root = Path(root)
        self.name = self.root.name + '-api'
        self.ini = PLUGIN / 'profile' / (self.name + '.ini')
        self.registry = PLUGIN / 'config.json'
        self.ctl = str(PANEL_CTL) if PANEL_CTL.is_file() else shutil.which('supervisorctl')

    def command(self, *args, check=True):
        return subprocess.run([self.ctl, '-c', str(CONF), *args], check=check, capture_output=True, text=True)

    def preflight(self):
        if not (PLUGIN / 'supervisor_main.py').is_file() or not CONF.is_file() or not self.ctl:
            raise RuntimeError('Install the official Supervisor plugin from Baota Software Store and start its service first')
        config = configparser.RawConfigParser()
        config.read(CONF)
        patterns = config.get('include', 'files', fallback='').split()
        if not any(fnmatch.fnmatch(str(self.ini), str(CONF.parent / p) if not p.startswith('/') else p) for p in patterns):
            raise RuntimeError('Supervisor does not include the official plugin profile/*.ini directory')
        result = self.command('pid')
        if not result.stdout.strip().isdigit():
            raise RuntimeError('Start the official Supervisor plugin service in Baota first')
        if self.ini.exists():
            existing = configparser.RawConfigParser()
            existing.read(self.ini)
            command = existing.get('program:' + self.name, 'command', fallback='')
            launcher = ['/www/server/panel/pyenv/bin/python', str(self.root / 'current/native_run.py'), str(self.root)]
            if not command.startswith(str(self.root) + '/') and shlex.split(command) != launcher:
                raise RuntimeError('Supervisor process name belongs to a different application: ' + self.name)
        self.records()  # Reject invalid registry data before changing the live service.

    def records(self):
        records = json.loads(self.registry.read_text()) if self.registry.exists() else []
        if not isinstance(records, list) or any(not isinstance(record, dict) for record in records):
            raise RuntimeError('Invalid Baota Supervisor config.json')
        return records

    def snapshot(self):
        return {'ini': self.ini.read_text() if self.ini.exists() else None,
                'record': [r for r in self.records() if r.get('program') == self.name]}

    def write_record(self, records):
        # Retain other applications, including changes made since our snapshot.
        unrelated = [r for r in self.records() if r.get('program') != self.name]
        atomic_write(self.registry, json.dumps(unrelated + records, ensure_ascii=False, indent=2), 0o644)

    def render(self):
        log = PLUGIN / 'log'
        return f'''[program:{self.name}]
command=/www/server/panel/pyenv/bin/python {self.root}/current/native_run.py {self.root}
directory={self.root}
user=root
umask=022
numprocs=1
process_name=%(program_name)s_%(process_num)02d
autostart=true
autorestart=true
startsecs=3
startretries=5
stopsignal=TERM
stopwaitsecs=30
stopasgroup=true
killasgroup=true
stdout_logfile={log}/{self.name}.out.log
stderr_logfile={log}/{self.name}.err.log
stdout_logfile_maxbytes=20MB
stderr_logfile_maxbytes=20MB
stdout_logfile_backups=3
stderr_logfile_backups=3
priority=999
'''

    def publish(self):
        self.ini.parent.mkdir(parents=True, exist_ok=True)
        (PLUGIN / 'log').mkdir(exist_ok=True)
        content = self.render()
        unchanged = self.ini.exists() and self.ini.read_text() == content
        atomic_write(self.ini, content, 0o644)
        self.write_record([{'program': self.name, 'command': '/www/server/panel/pyenv/bin/python ' + str(self.root / 'current/native_run.py') + ' ' + str(self.root),
                            'directory': str(self.root), 'user': 'root', 'priority': '999', 'numprocs': '1', 'ps': 'Starpleats API', 'runStatus': ''}])
        self.command('reread')
        self.command('update', self.name)
        # A changed configuration starts/restarts via update. An unchanged one
        # still needs restarting because the binary symlink was replaced.
        if unchanged:
            self.command('restart', self.name + ':*')
        elif 'RUNNING' not in self.command('status', self.name + ':*', check=False).stdout:
            self.command('start', self.name + ':*')

    def restore(self, snapshot):
        self.command('stop', self.name + ':*', check=False)
        if snapshot['ini'] is None:
            self.ini.unlink(missing_ok=True)
        else:
            atomic_write(self.ini, snapshot['ini'], 0o644)
        self.write_record(snapshot['record'])
        self.command('reread')
        self.command('update', self.name)
        if snapshot['ini'] is not None:
            self.command('start', self.name + ':*', check=False)
