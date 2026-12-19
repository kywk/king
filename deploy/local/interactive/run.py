#!/usr/bin/env python3
"""Persistent, loopback-only King + Kong + LDAP development environment."""

import argparse
import json
import os
from pathlib import Path
import secrets
import ssl
import subprocess
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlsplit
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parent
STATE = Path.home() / ".local/state/king-local"
ORIGIN = "https://127.0.0.1:19444"
IDP = ORIGIN + "/idp"
ISSUER = IDP + "/realms/king"
BASE_DN = "dc=king,dc=test"
TARGETS = {"dev": (19001, 19000, 19181), "prod": (29001, 29000, 19182)}
USERS = {
    "king-admin": ("USER_ADMIN_PASSWORD", ["king-admins"], ["dev", "prod"]),
    "king-dev": ("USER_DEV_PASSWORD", ["king-devs"], ["dev"]),
    "king-guest": ("USER_GUEST_PASSWORD", [], []),
    "king-bind": ("LDAP_BIND_PASSWORD", ["lldap_strict_readonly"], []),
}


def write_json(path, value, mode=0o600):
    path.write_text(json.dumps(value, indent=2) + "\n")
    path.chmod(mode)


def prepare():
    STATE.mkdir(mode=0o700, parents=True, exist_ok=True)
    secret_file = STATE / "secrets.json"
    if not secret_file.exists():
        keys = [
            "DEV_DB_PASSWORD", "PROD_DB_PASSWORD", "KING_DB_PASSWORD",
            "OIDC_CLIENT_SECRET", "SESSION_KEY", "DEV_ADMIN_REF", "PROD_ADMIN_REF",
            "LDAP_ADMIN_PASSWORD", "LDAP_JWT_SECRET", "LDAP_KEY_SEED",
            "KEYCLOAK_ADMIN_PASSWORD", *[spec[0] for spec in USERS.values()],
        ]
        write_json(secret_file, {key: secrets.token_hex(32) for key in keys})
    values = json.loads(secret_file.read_text())
    env = {**values, "KING_LOCAL_STATE_DIR": str(STATE)}
    (STATE / "compose.env").write_text("".join(f"{key}={value}\n" for key, value in env.items()))
    write_json(STATE / "accounts.json", {
        "king": {user: values[spec[0]] for user, spec in USERS.items() if user != "king-bind"},
        "lldap": {"admin": values["LDAP_ADMIN_PASSWORD"]},
        "keycloak": {"local-admin": values["KEYCLOAK_ADMIN_PASSWORD"]},
    })

    cert, key = STATE / "tls.crt", STATE / "tls.key"
    if not cert.exists() or not key.exists():
        subprocess.run([
            "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "365",
            "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1",
            "-keyout", str(key), "-out", str(cert),
        ], check=True, stderr=subprocess.DEVNULL)
    cert.chmod(0o644)
    key.chmod(0o600)

    users = STATE / "ldap/user-configs"
    groups = STATE / "ldap/group-configs"
    imports = STATE / "import"
    for directory in (users, groups, imports):
        directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    # Only the current macOS user can enter STATE. The containers read these
    # individual bind mounts using their own UIDs.
    imports.chmod(0o755)
    for group in ("king-admins", "king-devs", "lldap_strict_readonly"):
        write_json(groups / f"{group}.json", {"name": group})
    for user, (password, memberships, _) in USERS.items():
        write_json(users / f"{user}.json", {
            "id": user, "email": f"{user}@king.test", "displayName": user,
            "firstName": "King", "lastName": user.removeprefix("king-"),
            "password": values[password], "groups": memberships,
        })
    write_json(STATE / "king-realm.json", {
        "realm": "king", "enabled": True, "sslRequired": "external",
        "registrationAllowed": False, "loginWithEmailAllowed": False,
        "clients": [{
            "clientId": "king-local", "protocol": "openid-connect", "enabled": True,
            "publicClient": False, "secret": values["OIDC_CLIENT_SECRET"],
            "standardFlowEnabled": True, "directAccessGrantsEnabled": False,
            "redirectUris": [ORIGIN + "/auth/callback"], "webOrigins": [ORIGIN],
            "attributes": {"pkce.code.challenge.method": "S256"},
        }],
    }, 0o644)
    return values


def compose(*args, **kwargs):
    env_file = STATE / "compose.env"
    if not env_file.exists():
        raise RuntimeError("Run up to initialize the local environment first.")
    env = os.environ.copy()
    for line in env_file.read_text().splitlines():
        env.pop(line.split("=", 1)[0], None)
    return subprocess.run([
        "docker", "compose", "-p", "king-local", "-f", str(ROOT / "compose.yaml"),
        "--env-file", str(env_file), *args,
    ], cwd=ROOT, env=env, check=True, **kwargs)


def http(url, method="GET", data=None, token=None, form=False, expected=(200,)):
    headers = {}
    if token:
        headers["Authorization"] = "Bearer " + token
    if data is not None:
        headers["Content-Type"] = "application/x-www-form-urlencoded" if form else "application/json"
        data = (urlencode(data) if form else json.dumps(data)).encode()
    request = Request(url, data=data, headers=headers, method=method)
    context = ssl.create_default_context(cafile=str(STATE / "tls.crt")) if url.startswith("https:") else None
    try:
        response = urlopen(request, timeout=10, context=context)
    except HTTPError as error:
        response = error
    with response:
        if response.status not in expected:
            raise RuntimeError(f"{method} {urlsplit(url).path}: HTTP {response.status}")
        body = response.read()
        if body and response.headers.get_content_type() == "application/json":
            return json.loads(body)
        return None


def wait_http(url, expected=(200,), timeout=180):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            return http(url, expected=expected)
        except (RuntimeError, URLError, TimeoutError, OSError, ValueError):
            time.sleep(2)
    raise RuntimeError(f"Timed out waiting for {urlsplit(url).path}")


def configure_identity(values):
    print("Provisioning LDAP users and Keycloak federation", flush=True)
    with (STATE / "ldap-bootstrap.log").open("w") as log:
        compose("exec", "-T", "--user", "0", "lldap", "/app/bootstrap.sh", stdout=log, stderr=subprocess.STDOUT)
    token = http(IDP + "/realms/master/protocol/openid-connect/token", "POST", form=True, data={
        "grant_type": "password", "client_id": "admin-cli", "username": "local-admin",
        "password": values["KEYCLOAK_ADMIN_PASSWORD"],
    })["access_token"]
    admin = IDP + "/admin/realms/king"

    def api(path="", method="GET", data=None, expected=(200,)):
        return http(admin + path, method, data, token, expected=expected)

    realm_id = api()["id"]
    provider_type = "org.keycloak.storage.UserStorageProvider"
    mapper_type = "org.keycloak.storage.ldap.mappers.LDAPStorageMapper"

    def component(parent, type_name, name, provider, config):
        query = "/components?" + urlencode({"parent": parent, "type": type_name, "name": name})
        items = [item for item in api(query) if item["name"] == name]
        if not items:
            api("/components", "POST", {
                "name": name, "parentId": parent, "providerType": type_name, "providerId": provider,
                "config": {key: [value] for key, value in config.items()},
            }, (201,))
            items = [item for item in api(query) if item["name"] == name]
        if len(items) != 1 or items[0]["providerId"] != provider:
            raise RuntimeError(f"Unexpected Keycloak component {name}")
        return items[0]["id"]

    ldap = component(realm_id, provider_type, "lldap", "ldap", {
        "enabled": "true", "priority": "0", "vendor": "other", "editMode": "READ_ONLY",
        "importEnabled": "true", "syncRegistrations": "false", "cachePolicy": "NO_CACHE",
        "connectionUrl": "ldap://lldap:3890", "authType": "simple", "startTls": "false",
        "bindDn": f"uid=king-bind,ou=people,{BASE_DN}", "bindCredential": values["LDAP_BIND_PASSWORD"],
        "usersDn": f"ou=people,{BASE_DN}", "usernameLDAPAttribute": "uid",
        "rdnLDAPAttribute": "uid", "uuidLDAPAttribute": "uid", "userObjectClasses": "person",
        "searchScope": "1", "pagination": "false", "connectionPooling": "true",
        "fullSyncPeriod": "-1", "changedSyncPeriod": "-1",
    })
    group_mapper = component(ldap, mapper_type, "ldap-groups", "group-ldap-mapper", {
        "groups.dn": f"ou=groups,{BASE_DN}", "group.name.ldap.attribute": "cn",
        "group.object.classes": "groupOfUniqueNames", "mode": "READ_ONLY",
        "membership.ldap.attribute": "uniqueMember", "membership.attribute.type": "DN",
        "membership.user.ldap.attribute": "uid", "user.roles.retrieve.strategy": "LOAD_GROUPS_BY_MEMBER_ATTRIBUTE",
        "groups.path": "/", "preserve.group.inheritance": "false", "drop.non.existing.groups.during.sync": "false",
    })
    storage = f"/user-storage/{ldap}"
    api(storage + f"/mappers/{group_mapper}/sync?direction=fedToKeycloak", "POST")
    api(storage + "/sync?action=triggerFullSync", "POST")

    targets = {
        slug: {"baseURL": f"http://127.0.0.1:{relay}", "secretRef": f"KING_SECRET_{slug.upper()}"}
        for slug, (_, _, relay) in TARGETS.items()
    }
    manifest = {
        "version": 1,
        "environments": [{"slug": slug, "displayName": slug.upper(), "isProduction": slug == "prod", "enabled": True, **target} for slug, target in targets.items()],
        "principals": [], "grants": [],
    }
    for user, (_, _, grants) in USERS.items():
        matches = api("/users?" + urlencode({"username": user, "exact": "true"}))
        if len(matches) != 1 or matches[0].get("federationLink") != ldap:
            raise RuntimeError(f"Keycloak user {user} did not come from LDAP")
        if grants:
            subject = matches[0]["id"]
            manifest["principals"].append({"subject": subject, "displayName": user, "disabled": False})
            for slug in grants:
                manifest["grants"].append({"subject": subject, "slug": slug, "role": "Administrator", "revoked": False})
    write_json(STATE / "import/policy.json", {"issuer": ISSUER, "targets": targets}, 0o644)
    write_json(STATE / "import/manifest.json", manifest, 0o644)
    compose("run", "--rm", "--no-deps", "init", "apply", "/bootstrap/policy.json", "/bootstrap/manifest.json")


def seed_gateways():
    # Reuse F1's fixed IDs and sample data in our own Compose project.
    sys.dont_write_bytecode = True
    sys.path.insert(0, str(ROOT.parent))
    from lab import fixtures

    for slug, (admin_port, proxy_port, _) in TARGETS.items():
        admin = f"http://127.0.0.1:{admin_port}"
        if http(admin + "/")["version"] != "3.9.5" or not http(admin + "/status")["database"]["reachable"]:
            raise RuntimeError(f"Unexpected {slug} Gateway version or database state")
        for path, body in fixtures(slug):
            result = http(admin + path, expected=(200, 404))
            if not result or not result.get("id"):
                http(admin + path, "PUT", body, expected=(200, 201))
        if wait_http(f"http://127.0.0.1:{proxy_port}/orders", timeout=30) != {"upstream": "king-local"}:
            raise RuntimeError(f"{slug} Gateway proxy did not reach the sample upstream")
        print(f"{slug}: Kong 3.9.5, Admin API and proxy OK", flush=True)


def up(build):
    values = prepare()
    compose("config", "-q")
    if build:
        compose("--parallel", "1", "build", "ui", "bff")
    compose("up", "-d", "--wait", "--wait-timeout", "180", "dev-gateway", "prod-gateway", "echo", "king-db", "lldap", "keycloak", "ui")
    discovery = wait_http(ISSUER + "/.well-known/openid-configuration")
    if discovery.get("issuer") != ISSUER:
        raise RuntimeError("Unexpected OIDC issuer")
    compose("run", "--rm", "--no-deps", "init", "migrate")
    initialized = STATE / "initialized"
    if not initialized.exists():
        configure_identity(values)
        seed_gateways()
    compose("up", "-d", "--wait", "--wait-timeout", "180", "bff")
    wait_http(ORIGIN + "/api/session", expected=(401,))
    for slug, (_, _, relay) in TARGETS.items():
        compose("exec", "-T", "bff", "wget", "-T", "5", "-q", "-O", "/dev/null", f"http://127.0.0.1:{relay}/")
        print(f"{slug}: BFF network to Kong Admin API OK", flush=True)
    initialized.touch()
    compose("ps")
    print(f"King: {ORIGIN}\nLocal test accounts: {STATE / 'accounts.json'}", flush=True)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["up", "status", "stop", "down"])
    parser.add_argument("--no-build", action="store_true", help="reuse already built King images")
    args = parser.parse_args()
    if args.action == "up":
        up(not args.no_build)
    else:
        compose({"status": "ps", "stop": "stop", "down": "down"}[args.action])


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, subprocess.CalledProcessError, URLError, OSError, ValueError) as error:
        sys.exit(f"King local: {error}")
