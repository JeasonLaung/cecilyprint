"""Shared deployment validation; production secrets never belong in the repository."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess


DEFAULTS = {
    "mode": "baota", "runtime": "native", "root": "/www/app/starpleats", "frontend_mode": "cloudflare",
    "site_domain": "www.starpleats.com", "www_domain": "",
    "admin_domain": "admin.starpleats.com", "api_domain": "api.starpleats.com",
    "app_port": 17791, "admin_port": 18081,
    "provision_host_services": False, "tls": True,
}


def action_settings(environ=None):
    """Translate individual Actions variables into the internal server config."""
    environ = os.environ if environ is None else environ
    settings = {}
    names = {
        "DEPLOY_MODE": "mode", "DEPLOY_PATH": "root", "DEPLOY_FRONTEND_MODE": "frontend_mode",
        "DEPLOY_RUNTIME": "runtime",
        "DEPLOY_SITE_DOMAIN": "site_domain", "DEPLOY_WWW_DOMAIN": "www_domain",
        "DEPLOY_ADMIN_DOMAIN": "admin_domain", "DEPLOY_API_DOMAIN": "api_domain",
        "DEPLOY_APP_PORT": "app_port", "DEPLOY_ADMIN_PORT": "admin_port",
        "DEPLOY_PROVISION_HOST_SERVICES": "provision_host_services", "DEPLOY_TLS": "tls",
        "DEPLOY_MANAGE_DNS": "manage_dns", "DEPLOY_DNS_PROXIED": "dns_proxied", "DEPLOY_PUBLIC_IP": "public_ip",
    }
    for name, key in names.items():
        value = environ.get(name, "").strip()
        if not value:
            continue
        if key in ("tls", "provision_host_services", "manage_dns", "dns_proxied"):
            if value.lower() not in ("true", "false"):
                raise ValueError(name + " must be true or false")
            value = value.lower() == "true"
        elif key.endswith("_port"):
            value = int(value)
        settings[key] = value
    settings.setdefault("provision_host_services", settings.get("mode", DEFAULTS["mode"]) == "baota")
    return settings


def load_config(path):
    config = DEFAULTS | json.loads(Path(path).read_text())
    if config["mode"] not in ("baota", "external"):
        raise ValueError("mode must be baota or external")
    if config["runtime"] not in ("native", "docker"):
        raise ValueError("runtime must be native or docker")
    if config["frontend_mode"] not in ("server", "cloudflare"):
        raise ValueError("frontend_mode must be server or cloudflare")
    root = config["root"]
    if not re.fullmatch(r"/(?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+", root) or ".." in Path(root).parts or root in ("/www", "/www/app", "/opt", "/etc", "/root", "/usr", "/var"):
        raise ValueError("root must be a dedicated absolute application directory")
    if config["www_domain"] in ("", config["site_domain"]):
        config["www_domain"] = config["site_domain"]
    domains = [config[k] for k in ("site_domain", "www_domain", "admin_domain", "api_domain")]
    required = [config[k] for k in ("site_domain", "admin_domain", "api_domain")]
    if any(not re.fullmatch(r"[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?\.[a-z]{2,}", d) for d in domains) \
            or len(set(required)) != 3 or (config["www_domain"] != config["site_domain"] and len(set(domains)) != 4):
        raise ValueError("Configure valid lowercase domains: distinct site, admin and api hosts; www is optional and must differ from the others when set")
    ports = [config[k] for k in ("app_port", "admin_port")]
    if len(set(ports)) != 2 or any(type(p) is not int or not 1024 <= p <= 65535 for p in ports):
        raise ValueError("Configure two distinct unprivileged ports")
    for key in ("tls", "provision_host_services", "manage_dns", "dns_proxied"):
        if key not in config:
            continue
        if type(config[key]) is not bool:
            raise ValueError(key + " must be a JSON boolean")
    return config


def read_env(path):
    values = {}
    for line in Path(path).read_text().splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        key, value = line.split("=", 1)
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
            quote = value[0]
            value = value[1:-1]
            if quote == "'":
                value = value.replace("\\'", "'").replace("\\\\", "\\")
        values[key.strip()] = value
    return values


def write_env(path, values):
    # Single quotes suppress interpolation of passwords containing '$'.
    lines = []
    for key, value in values.items():
        if not re.fullmatch(r"[A-Z][A-Z0-9_]*", key) or "\n" in value or "\r" in value:
            raise ValueError("Invalid environment entry")
        lines.append(key + "='" + value.replace("\\", "\\\\").replace("'", "\\'") + "'")
    Path(path).write_text("\n".join(lines) + "\n")
    Path(path).chmod(0o600)


def mysql_settings(env):
    match = re.fullmatch(r"([^:]+):(.*?)@tcp\(([^:]+):(\d+)\)/([A-Za-z0-9_]+)(?:\?.*)?", env["MYSQL_DSN"])
    if not match:
        raise ValueError("MYSQL_DSN must use a TCP endpoint and a simple database name")
    user, password, host, port, database = match.groups()
    return user, password, host, port, database


def mysql_command(env, dump=False):
    user, password, host, port, database = mysql_settings(env)
    tool = "mysqldump" if dump else "mysql"
    binary = shutil.which(tool) or "/www/server/mysql/bin/" + tool
    args = [binary, "--host=" + host, "--port=" + port, "--user=" + user]
    if dump:
        args += ["--single-transaction", "--quick", "--hex-blob", "--set-gtid-purged=OFF", "--no-tablespaces"]
    else:
        args += ["--batch", "--skip-column-names"]
    return args + [database], {**os.environ, "MYSQL_PWD": password}


def query(env, sql):
    command, process_env = mysql_command(env)
    return subprocess.check_output(command + ["-e", sql], env=process_env, text=True).strip()
