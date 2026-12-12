#!/usr/bin/env bash
# Runs against disposable King data and the F1 Gateway pair only.
set -euo pipefail
cd "$(dirname "$0")/../.."
case "${1:-all}" in
  auth) ;;
  read|browser|all) python3 deploy/local/lab.py check ;;
  *) echo "usage: bash deploy/local/check.sh [auth|read|browser|all]" >&2; exit 2 ;;
esac
umask 077
tmp=$(mktemp -d)
pg=
pids=()
cleanup() {
  for pid in "${pids[@]:-}"; do
    if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; fi
  done
  if [[ -n "$pg" ]]; then docker rm -fv "$pg" >/dev/null; fi
  rm -rf -- "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

export KING_ORIGIN=https://127.0.0.1:19443 KING_LISTEN=127.0.0.1:19191
export KING_LOCAL=true KING_OIDC_ISSUER=http://127.0.0.1:19190 KING_OIDC_CLIENT_ID=king-local
export KING_IMPORT_ACTOR=local-check
export KING_OIDC_CLIENT_SECRET KING_KEY KING_SECRET_DEV KING_SECRET_PROD POSTGRES_PASSWORD
KING_OIDC_CLIENT_SECRET=$(openssl rand -hex 32)
KING_KEY=$(openssl rand -hex 32)
KING_SECRET_DEV=$(openssl rand -hex 16)
KING_SECRET_PROD=$(openssl rand -hex 16)
POSTGRES_PASSWORD=$(openssl rand -hex 24)
unset KING_TEST_SUB KING_WRITE_ENVIRONMENTS KING_WRITE_RESOURCES
export KING_DEMO_ENVIRONMENTS=dev,prod
if [[ "${1:-all}" = all || "${1:-}" = browser ]]; then
  export KING_WRITE_ENVIRONMENTS=dev,prod
  export KING_WRITE_RESOURCES=dev:services,dev:routes,prod:services,prod:routes,prod:plugins
fi
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$tmp/key" -out "$tmp/cert" -days 1 \
  -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 2>/dev/null
export KING_TEST_DIR="$tmp"
(
  cd backend
  go build -o "$tmp/db" ./cmd/king-db
  go build -o "$tmp/bff" ./cmd/king
  go build -o "$tmp/issuer" ../tests/identity/issuer.go
)
pg=$(docker run -d --rm -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:16.11-alpine)
export KING_DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@$(docker port "$pg" 5432/tcp)/postgres?sslmode=disable"
export KING_TEST_DATABASE_URL="$KING_DATABASE_URL"
for attempt in {1..30}; do
  if docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep 1
done
if [[ "${KING_FULL_TEST:-}" = 1 ]]; then
  (cd backend && go test ./...)
fi
"$tmp/db" migrate
python3 - "$tmp" <<'PY'
import json, os, pathlib, sys
directory = pathlib.Path(sys.argv[1])
targets = {s: dict(baseURL=f"http://127.0.0.1:{p}", secretRef="KING_SECRET_"+s.upper())
           for s,p in (("dev",18001), ("prod",28001))}
policy = dict(issuer=os.environ["KING_OIDC_ISSUER"], targets=targets)
manifest = dict(version=1, principals=[dict(subject="king-admin",displayName="Local Admin",disabled=False)],
    grants=[dict(subject="king-admin",slug=s,role="Administrator",revoked=False) for s in targets],
    environments=[dict(slug=s,displayName=s.upper(),isProduction=s=="prod",enabled=True,**v) for s,v in targets.items()])
for name, obj in [("policy", policy), ("manifest", manifest)]:
    (directory/name).write_text(json.dumps(obj))
PY
"$tmp/db" apply "$tmp/policy" "$tmp/manifest"
wait_http() {
  for attempt in {1..30}; do
    kill -0 "$2" || return 1
    if curl --max-time 1 -s -o /dev/null "$1"; then return; fi
    sleep 1
  done
  return 1
}
"$tmp/issuer" &
pids+=("$!")
wait_http "$KING_OIDC_ISSUER/.well-known/openid-configuration" "$!"
"$tmp/bff" &
pids+=("$!")
wait_http "http://$KING_LISTEN/api/session" "$!"
node tests/playwright/king-check.mjs "${1:-all}"
if [[ "${1:-all}" = all ]]; then
  pairs=$(docker exec "$pg" psql -U postgres -Atc "
    SELECT count(*) FROM audit_event i JOIN audit_event r USING (request_id)
    WHERE i.phase='intent' AND r.phase='result' AND r.outcome='succeeded'")
  echo "Audited changes: $pairs"
  [[ "$pairs" = 18 ]]
fi
