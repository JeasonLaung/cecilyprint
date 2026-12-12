"""Package the runner-built API binary and admin assets for native deployment."""
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile


def main():
    output = Path(sys.argv[1]).resolve()
    output.mkdir(parents=True, exist_ok=True)
    commit = subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip()
    if not re.fullmatch('[a-f0-9]{40}', commit):
        raise ValueError('Expected a full source commit')
    with tempfile.TemporaryDirectory(prefix='starpleats-package-') as directory:
        payload = Path(directory)
        source = output / 'server'
        if source.read_bytes()[:5] != b'\x7fELF\x02':
            raise ValueError('Expected a Linux 64-bit binary: server')
        shutil.copy2(source, payload / 'server')
        if not Path('backend/web/dist/index.html').is_file():
            raise ValueError('Build the admin first')
        shutil.copytree('backend/web/dist', payload / 'admin-dist')
        for name in ('native_run.py', 'common.py'):
            shutil.copy2(Path(__file__).with_name(name), payload / name)
        files = {str(p.relative_to(payload)): hashlib.sha256(p.read_bytes()).hexdigest() for p in payload.rglob('*') if p.is_file()}
        (payload / 'manifest.json').write_text(json.dumps({'commit': commit, 'platform': 'linux/amd64', 'files': files}, indent=2))
        archive = output / 'release.tar.gz'
        with tarfile.open(archive, 'w:gz') as bundle:
            for path in payload.iterdir():
                bundle.add(path, arcname=path.name)
        (output / 'release.sha256').write_text(hashlib.sha256(archive.read_bytes()).hexdigest() + '\n')
        print('Native release packaged:', commit)


if __name__ == '__main__':
    main()
