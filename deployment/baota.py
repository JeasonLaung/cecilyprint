"""Register PHP-list sites and publish versioned vhosts with validation and rollback."""
from datetime import datetime
from pathlib import Path
import re
import sqlite3
import string
import subprocess


PANEL = Path("/www/server/panel")
NGINX = "/www/server/nginx/sbin/nginx"
WWW_ROOT = Path("/www/wwwroot")
ACME_ROOT = Path("/var/www/starpleats-acme")


def publish(config, verify=None):
    if config["www_domain"] in ("", config["site_domain"]):
        config = config | {"www_domain": config["site_domain"]}
    root = Path(config["root"])
    vhost = PANEL / "vhost/nginx"
    database = PANEL / "data/db/site.db"
    if not database.exists():
        database = PANEL / "data/default.db"
    if not database.exists() or not vhost.is_dir():
        raise RuntimeError("Baota site database/Nginx configuration not found")
    subprocess.run([NGINX, "-t"], check=True)
    backup = root / "backups" / ("vhost-" + datetime.now().strftime("%Y%m%d%H%M%S%f"))
    backup.mkdir(parents=True, mode=0o700)
    connection = sqlite3.connect(database, timeout=30)
    snapshot = sqlite3.connect(backup / "site.db")
    connection.backup(snapshot)
    snapshot.close()
    template_dir = Path(__file__).parent / "vhost"
    template = string.Template((template_dir / "site.conf.template").read_text())
    proxy = (template_dir / "proxy.conf.template").read_text()
    changed = []
    now = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    pages_owned = config["frontend_mode"] == "cloudflare"
    if not pages_owned:
        raise ValueError("Starpleats vhosts assume the storefront is hosted on Cloudflare Pages")
    try:
        connection.execute("BEGIN IMMEDIATE")
        native = config.get("runtime") == "native"
        roles = ["site", "admin", "api"]
        if config["www_domain"] != config["site_domain"]:
            roles.insert(1, "www")
        for role in roles:
            domain = config[role + "_domain"]
            conf = vhost / (domain + ".conf")
            # Refuse ambiguous custom mappings rather than add duplicate server_name blocks.
            for other in vhost.glob("*.conf"):
                names = [name for group in re.findall(r"server_name\s+([^;]+);", other.read_text(errors="replace")) for name in group.split()]
                if other != conf and domain in names:
                    raise RuntimeError("Domain already belongs to another vhost: " + str(other))
            old = conf.read_bytes() if conf.exists() else None
            if old is not None:
                (backup / conf.name).write_bytes(old)
            site_root = WWW_ROOT / domain
            if native and role == "admin":
                site_root = root / "data" / "admin"
                if not site_root.is_symlink() or not (site_root / "index.html").is_file():
                    raise RuntimeError("Native static release not ready: " + str(site_root))
            if not site_root.exists():
                site_root.mkdir(parents=True, exist_ok=True)
                site_root.chmod(0o755)
            extension = vhost / "extension" / domain
            extension.mkdir(parents=True, exist_ok=True)
            acme = ACME_ROOT
            if not acme.exists():
                acme.mkdir(parents=True, exist_ok=True)
                acme.chmod(0o755)
            cert_dir = PANEL / "vhost/cert" / domain
            cert, key = cert_dir / "fullchain.pem", cert_dir / "privkey.pem"
            if config["tls"] and (not cert.exists() or not key.exists()) and old:
                cert_match = re.search(rb"ssl_certificate\s+([^;]+);", old)
                key_match = re.search(rb"ssl_certificate_key\s+([^;]+);", old)
                if cert_match and key_match:
                    cert, key = Path(cert_match[1].decode().strip()), Path(key_match[1].decode().strip())
            if config["tls"]:
                if not cert.is_file() or not key.is_file():
                    raise RuntimeError("Missing TLS certificate for " + domain + "; configure DEPLOY_TLS_BUNDLE or install certificates in Baota")
                tls_listen = "listen 443 ssl;"
                tls_config = f"ssl_certificate {cert};\n    ssl_certificate_key {key};\n    ssl_protocols TLSv1.2 TLSv1.3;\n    error_page 497 https://$host$request_uri;"
            else:
                tls_listen = tls_config = ""
            extra_locations = ""
            if role in ("site", "www") and pages_owned:
                # Cloudflare Pages owns the public hostname; this origin block must not serve or proxy back to itself.
                upstream = "return 404;"
            elif native and role == "admin":
                upstream = "try_files $uri $uri/ /index.html;"
                api_proxy = proxy.replace("$PROXY_URL", "http://127.0.0.1:" + str(config["app_port"]))
                extra_locations = ("location /api/ {\n" + api_proxy + "}\n"
                                   "location /static/files/ {\n" + api_proxy + "}\n"
                                   "location ~ /\\. { deny all; }\n"
                                   "location ~* /(?:build\\.log|upload\\.zip)$ { deny all; }")
            elif role == "site":
                upstream = "return 301 " + ("https" if config["tls"] else "http") + "://" + config["www_domain"] + "$request_uri;"
            else:
                port = config[{"admin": "admin_port", "api": "app_port"}[role]]
                upstream = proxy.replace("$PROXY_URL", "http://127.0.0.1:" + str(port))
            rendered = template.substitute(DOMAIN=domain, SITE_ROOT=site_root, ACME_ROOT=acme,
                                           TLS_LISTEN=tls_listen, TLS_CONFIG=tls_config,
                                           EXTENSION_GLOB=extension / "*.conf", UPSTREAM=upstream,
                                           EXTRA_LOCATIONS=extra_locations)
            row = connection.execute("SELECT id FROM sites WHERE name=?", (domain,)).fetchone()
            owner = connection.execute("SELECT pid FROM domain WHERE name=? AND port=80", (domain,)).fetchone()
            if owner and (not row or owner[0] != row[0]):
                raise RuntimeError("Domain registered to a different Baota site: " + domain)
            if not row:
                columns = {r[1] for r in connection.execute("PRAGMA table_info(sites)")}
                values = {"name": domain, "path": str(site_root), "status": "1", "index": "index.html",
                          "ps": "Starpleats " + role, "addtime": now, "project_type": "PHP"}
                values = {k: v for k, v in values.items() if k in columns}
                cursor = connection.execute("INSERT INTO sites (" + ",".join('"' + k + '"' for k in values) + ") VALUES (" + ",".join("?" for _ in values) + ")", list(values.values()))
                site_id = cursor.lastrowid
                print("Registered Baota PHP site:", domain, flush=True)
            else:
                site_id = row[0]
                if native:
                    connection.execute("UPDATE sites SET path=? WHERE id=?", (str(site_root), site_id))
                print("Existing Baota site:", domain, flush=True)
            if not owner:
                connection.execute("INSERT INTO domain(pid,name,port,addtime) VALUES(?,?,80,?)", (site_id, domain, now))
            changed.append((conf, old))
            temporary = conf.with_suffix(".conf.next")
            temporary.write_text(rendered)
            temporary.replace(conf)
        subprocess.run([NGINX, "-t"], check=True)
        subprocess.run([NGINX, "-s", "reload"], check=True)
        if verify:
            verify()
        connection.commit()
        print("Baota vhosts published; backup:", backup, flush=True)
    except BaseException:
        connection.rollback()
        for conf, old in reversed(changed):
            if old is None:
                conf.unlink(missing_ok=True)
            else:
                conf.write_bytes(old)
        subprocess.run([NGINX, "-t"], check=False)
        subprocess.run([NGINX, "-s", "reload"], check=False)
        raise
    finally:
        connection.close()
