#!/usr/bin/env python3
"""King B1 local Gateway fixtures."""

import argparse
import http.client
import json
import os
from pathlib import Path
import secrets
import subprocess

ROOT = Path(__file__).resolve().parent
PORTS = {"dev": 18001, "prod": 28001}
ORDERS = "11111111-1111-4111-8111-111111111111"
ROUTE = "22222222-2222-4222-8222-222222222222"
ALICE = "33333333-3333-4333-8333-333333333333"


def fixtures(slug):
    yield f"/services/{ORDERS}", {"name": "orders", "host": f"{slug}.example.test"}
    yield f"/routes/{ROUTE}", {
        "name": "orders-api",
        "service": {"id": ORDERS},
        "paths": ["/orders"],
    }
    yield f"/consumers/{ALICE}", {"username": "alice"}
    for i in range(1, 101):
        yield f"/services/44444444-4444-4444-8444-{i:012d}", {
            "name": f"sample-{i:03d}",
            "host": f"sample-{i:03d}.{slug}.example.test",
        }


def run(slug, action):
    port = PORTS[slug]
    key = ROOT / f"{slug}.local"

    def compose(*args, capture=False):
        return subprocess.run(
            ["docker", "compose", "-p", f"king-b1-{slug}", "-f", "compose.yaml", *args],
            cwd=ROOT,
            env=dict(
                os.environ,
                LAB_PORT=str(port),
                LAB_PASSWORD=key.read_text() if key.exists() else "unused",
            ),
            check=True,
            text=True,
            stdout=subprocess.PIPE if capture else None,
        ).stdout

    if action in ("reset", "down"):
        compose("down", "--volumes")
        if action == "down":
            key.unlink(missing_ok=True)
            return
    if action != "check":
        if not key.exists():
            with open(key, "x", opener=lambda p, f: os.open(p, f, 0o600)) as file:
                file.write(secrets.token_hex(32))
        compose("up", "-d", "--wait", "--wait-timeout", "120")

    address = compose("port", "gateway", "8001", capture=True).strip()
    if address != f"127.0.0.1:{port}":
        raise SystemExit(f"{slug}: unexpected Admin API binding {address}")
    api = http.client.HTTPConnection("127.0.0.1", port, timeout=5)

    def request(path, body=None):
        method = "GET" if body is None else "PUT"
        if body is None:
            api.request(method, path)
        else:
            api.request(method, path, json.dumps(body), {"Content-Type": "application/json"})
        response = api.getresponse()
        data = response.read()
        if not 200 <= response.status < 300:
            raise SystemExit(f"{slug}: {method} {path} HTTP {response.status}")
        return json.loads(data)

    if request("/")["version"] != "3.9.5" or not request("/status")["database"]["reachable"]:
        raise SystemExit(f"{slug}: expected Kong OSS 3.9.5 with a reachable database")
    if action != "check":
        for path, body in fixtures(slug):
            request(path, body)
    services = {
        item["id"]: item for item in request("/services?size=1000")["data"]
    }
    for path, expected in fixtures(slug):
        _, kind, uid = path.split("/")
        actual = services.get(uid, {}) if kind == "services" else request(path)
        if actual.get("id") != uid or any(actual.get(k) != v for k, v in expected.items()):
            raise SystemExit(f"{slug}: unexpected fixture at {path}")
    api.close()
    print(f"{slug}: http://{address} Kong 3.9.5 OK, orders -> {slug}.example.test", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["up", "check", "reset", "down"])
    parser.add_argument("target", choices=[*PORTS, "all"], default="all", nargs="?")
    args = parser.parse_args()
    for target in PORTS if args.target == "all" else [args.target]:
        run(target, args.action)
