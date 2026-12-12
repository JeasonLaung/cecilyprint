"""Provision existing Baota MySQL and a native Redis service, without schema migration."""
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time

from common import mysql_settings, query


def provision(config, env):
    user, password, host, port, database = mysql_settings(env)
    if host not in ("127.0.0.1", "localhost") or port != "3306":
        raise ValueError("Host provisioning requires local MySQL on port 3306")
    if not re.fullmatch(r"[A-Za-z0-9_]+", user):
        raise ValueError("Invalid MySQL username")
    # public.M decrypts Baota's stored root password. Never reset server credentials.
    panel = Path("/www/server/panel")
    previous = Path.cwd()
    os.chdir(panel)
    sys.path.insert(0, str(panel / "class"))
    try:
        import public
        root_password = public.M("config").where("id=?", (1,)).getField("mysql_root")
        mysql = "/www/server/mysql/bin/mysql"
        def admin(sql):
            return subprocess.check_output([mysql, "-uroot", "-N", "-e", sql], env={**os.environ, "MYSQL_PWD": root_password}, text=True)
        admin("CREATE DATABASE IF NOT EXISTS `" + database + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
        # Verify existing application credentials before changing any account.
        try:
            query(env, "SELECT 1")
        except subprocess.CalledProcessError:
            accounts = admin("SELECT COUNT(*) FROM mysql.user WHERE user='" + user + "'").strip()
            if accounts != "0":
                raise RuntimeError("Existing MySQL account does not accept DEPLOY_ENV credentials; correct the GitHub secret") from None
            # Hex string avoids quoting errors and keeps passwords out of process arguments.
            sql = ("SET @p=CONVERT(0x" + password.encode().hex() + " USING utf8mb4); "
                   "SET @s=CONCAT('CREATE USER ''" + user + "''@''127.0.0.1'' IDENTIFIED BY ',QUOTE(@p)); "
                   "PREPARE stmt FROM @s; EXECUTE stmt; DEALLOCATE PREPARE stmt; "
                   "GRANT ALL ON `" + database + "`.* TO '" + user + "'@'127.0.0.1';")
            subprocess.run([mysql, "-uroot"], input=sql, text=True, env={**os.environ, "MYSQL_PWD": root_password}, check=True, stdout=subprocess.DEVNULL)
            query(env, "SELECT 1")
    finally:
        os.chdir(previous)
    address = env.get("REDIS_ADDR", "127.0.0.1:6379")
    if address != "127.0.0.1:6379":
        raise ValueError("Host provisioning requires REDIS_ADDR=127.0.0.1:6379")
    import socket
    with socket.socket() as sock:
        running = sock.connect_ex(("127.0.0.1", 6379)) == 0
    if not running:
        binary = shutil.which("redis-server")
        if not binary:
            subprocess.run(["apt-get", "update", "-qq"], check=True)
            # Prevent the distribution's default unit from starting before authentication
            # is configured; our dedicated unit below owns this host instance.
            subprocess.run(["systemctl", "mask", "redis-server.service"], check=True)
            subprocess.run(["apt-get", "install", "-y", "redis-server", "redis-tools"], check=True)
            binary = shutil.which("redis-server")
            if not binary:
                raise RuntimeError("redis-server package installed without an executable")
        password = env.get("REDIS_PASSWORD", "")
        if not password or not re.fullmatch(r"[A-Za-z0-9_-]{24,}", password):
            raise ValueError("Set a REDIS_PASSWORD of at least 24 alphanumeric/underscore/hyphen characters")
        redis_dir = Path(config["root"]) / "host-redis"
        redis_dir.mkdir(exist_ok=True, mode=0o700)
        config_file = redis_dir / "redis.conf"
        config_file.write_text(f"bind 127.0.0.1\nport 6379\nprotected-mode yes\nrequirepass {password}\ndir {redis_dir}\nappendonly yes\ndaemonize no\n")
        config_file.chmod(0o600)
        unit = Path("/etc/systemd/system/starpleats-redis.service")
        unit.write_text(f"[Unit]\nDescription=Starpleats host Redis\nAfter=network.target\n[Service]\nExecStart={binary} {config_file}\nRestart=always\nUMask=0077\n[Install]\nWantedBy=multi-user.target\n")
        subprocess.run(["systemctl", "daemon-reload"], check=True)
        subprocess.run(["systemctl", "reset-failed", "starpleats-redis"], check=False)
        subprocess.run(["systemctl", "enable", "--now", "starpleats-redis"], check=True)
    # Verify authentication on both newly provisioned and pre-existing services.
    redis_cli = shutil.which("redis-cli") or "/www/server/redis/src/redis-cli"
    for attempt in range(20):
        try:
            response = subprocess.check_output([redis_cli, "-h", "127.0.0.1", "-p", "6379", "ping"], env={**os.environ, "REDISCLI_AUTH": env.get("REDIS_PASSWORD", "")}, text=True)
            break
        except subprocess.CalledProcessError:
            if attempt == 19:
                raise
            time.sleep(0.5)
    if response.strip() != "PONG":
        raise RuntimeError("Host Redis authentication failed")
