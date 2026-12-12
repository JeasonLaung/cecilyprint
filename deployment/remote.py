"""GitHub runner SSH plumbing. All host-specific values come from GitHub settings."""
import os
from pathlib import Path
import re
import shlex
import subprocess
import tarfile
import tempfile


def connection(host=None):
    host = os.environ["DEPLOY_HOST"] if host is None else host
    user = os.environ.get("DEPLOY_USER", "root") or "root"
    port = os.environ.get("DEPLOY_PORT", "22") or "22"
    if not re.fullmatch(r"[a-zA-Z0-9.-]+", host) or not re.fullmatch(r"[a-zA-Z0-9_-]+", user) or not port.isdigit():
        raise ValueError("Invalid SSH destination")
    directory = Path(tempfile.mkdtemp(prefix="starpleats-ssh-"))
    directory.chmod(0o700)
    key = directory / "key"
    key.write_text(os.environ["DEPLOY_SSH_KEY"] + "\n")
    key.chmod(0o600)
    known = directory / "known_hosts"
    known.write_text(os.environ["DEPLOY_KNOWN_HOSTS"] + "\n")
    return ["ssh", "-i", str(key), "-p", port, "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
            "-o", "UserKnownHostsFile=" + str(known), "-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=30",
            "-o", "ServerAliveCountMax=10", user + "@" + host], directory


def remote(ssh, command, **kwargs):
    return subprocess.run(ssh + [command], check=True, **kwargs)


def stage(ssh, files):
    incoming = remote(ssh, "umask 077; mktemp -d /tmp/starpleats-deploy.XXXXXXXX", capture_output=True, text=True).stdout.strip()
    if not re.fullmatch(r"/tmp/starpleats-deploy\.[A-Za-z0-9]+", incoming):
        raise ValueError("Unexpected remote staging directory")
    archive_path = files / "payload.tar"
    with tarfile.open(archive_path, "w") as archive:
        for file in files.iterdir():
            if file != archive_path:
                archive.add(file, arcname=file.name, filter=lambda t: None if "__pycache__" in t.name else t)
    with archive_path.open("rb") as stream:
        remote(ssh, "tar -xf - -C " + shlex.quote(incoming), stdin=stream)
    return incoming
