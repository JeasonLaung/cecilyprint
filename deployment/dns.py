"""Optional Cloudflare DNS cutover, invoked only after origin deployment succeeds."""
import ipaddress
import json
import os
import urllib.request
import urllib.parse


def cutover(config):
    if not config.get("manage_dns", False):
        print("DNS automation disabled; existing DNS left in place")
        return
    token = os.environ.get("CLOUDFLARE_DNS_API_TOKEN") or os.environ.get("CLOUDFLARE_API_TOKEN")
    zone = os.environ.get("CLOUDFLARE_ZONE_ID")
    address = config.get("public_ip") or os.environ["DEPLOY_HOST"]
    ip = ipaddress.ip_address(address)
    if not token:
        raise ValueError("Set CLOUDFLARE_DNS_API_TOKEN in GitHub for DNS cutover")
    if not zone:
        request = urllib.request.Request("https://api.cloudflare.com/client/v4/zones?name=" + urllib.parse.quote(config["site_domain"]),
                                         headers={"Authorization": "Bearer " + token})
        with urllib.request.urlopen(request, timeout=30) as response:
            result = json.load(response)
        if not result.get("success") or len(result.get("result", [])) != 1:
            raise RuntimeError("Unable to resolve Cloudflare zone; configure CLOUDFLARE_ZONE_ID and a DNS-edit token")
        zone = result["result"][0]["id"]
    kind = "AAAA" if ip.version == 6 else "A"
    def api(path, method="GET", data=None):
        request = urllib.request.Request("https://api.cloudflare.com/client/v4/zones/" + zone + path,
            headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
            data=json.dumps(data).encode() if data else None, method=method)
        with urllib.request.urlopen(request, timeout=30) as response:
            result = json.load(response)
        if not result["success"]:
            raise RuntimeError("Cloudflare DNS operation failed")
        return result["result"]
    # Pages hostnames (site/www) resolve to Cloudflare; only server origins are cutover here.
    roles = ("api", "admin") if config["frontend_mode"] == "cloudflare" else ("site", "www", "api", "admin")
    before = []
    try:
        for role in roles:
            name = config[role + "_domain"]
            records = api("/dns_records?name=" + urllib.parse.quote(name))
            if any(r["type"] not in (kind, "TXT") for r in records):
                raise RuntimeError("DNS contains a conflicting address/CNAME for " + name)
            addresses = [r for r in records if r["type"] == kind]
            if len(addresses) > 1:
                raise RuntimeError("Multiple DNS addresses for " + name)
            old = addresses[0] if addresses else None
            payload = {"type": kind, "name": name, "content": str(ip), "ttl": 1, "proxied": config.get("dns_proxied", True)}
            result = api("/dns_records" + ("/" + old["id"] if old else ""), "PUT" if old else "POST", payload)
            before.append((old, result["id"]))
            print("DNS origin updated:", name, str(ip), flush=True)
    except BaseException:
        for old, record_id in reversed(before):
            if old:
                api("/dns_records/" + record_id, "PUT", {k: old[k] for k in ("type", "name", "content", "ttl", "proxied")})
            else:
                api("/dns_records/" + record_id, "DELETE")
        raise
