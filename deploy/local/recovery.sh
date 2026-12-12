#!/usr/bin/env bash
# Offline management DB drill. No host ports, mounts or inherited database URLs.
set -euo pipefail
cd "$(dirname "$0")/../../backend"
umask 077
tmp=$(mktemp -d)
pg=
cleanup() {
  rm -f "$tmp/king-db"
  rmdir "$tmp"
  if [[ -n "$pg" ]]; then docker rm -fv "$pg" >/dev/null; fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM

export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
pg=$(docker run -d --rm --network none -e POSTGRES_PASSWORD postgres:16.11-alpine)
case $(docker exec "$pg" uname -m) in
  aarch64) arch=arm64 ;;
  x86_64) arch=amd64 ;;
  *) echo 'Unsupported PostgreSQL container architecture' >&2; exit 1 ;;
esac
env -u GOROOT CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "$tmp/king-db" ./cmd/king-db
docker cp "$tmp/king-db" "$pg:/tmp/king-db"
for attempt in {1..30}; do
  if docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  if [[ "$attempt" = 30 ]]; then echo "PostgreSQL startup timed out" >&2; exit 1; fi
  sleep 1
done

sql() {
  docker exec -i "$pg" psql -XqAt -v ON_ERROR_STOP=1 -U postgres -d "$@"
}
docker exec -e KING_DATABASE_URL='host=/var/run/postgresql user=postgres dbname=postgres' "$pg" /tmp/king-db migrate
sql postgres <<'SQL'
INSERT INTO principal (issuer,subject,display_name) VALUES ('local','operator','Recovery');
INSERT INTO environment (slug,display_name,base_url,is_production,secret_ref,enabled)
VALUES ('dev','DEV','https://dev.example.test',false,'KING_SECRET_DEV',true);
INSERT INTO grant_binding (principal_id,environment_id,role) VALUES (1,1,'Administrator');
INSERT INTO session (token_hash,principal_id,csrf_secret_ref,expires_at)
VALUES (sha256('token'),1,'local',now()+interval '1 hour');
INSERT INTO preview (id_hash,session_id,environment_id,revision,key_version,request_mac,before_mac)
VALUES (sha256('preview'),1,1,1,'local',sha256('request'),sha256('before'));
INSERT INTO audit_event (request_id,principal_id,environment_id,revision,action,resource_id,phase,outcome)
VALUES ('drill',1,1,1,'update','orders','intent','pending'),
       ('drill',1,1,1,'update','orders','result','unknown');
SQL

audit='SELECT row_to_json(a) FROM audit_event a ORDER BY event_id'
before=$(sql postgres -c "$audit")
docker exec "$pg" pg_dump -U postgres -Fc -f /tmp/king.dump postgres
docker exec "$pg" createdb -U postgres restored
start=$SECONDS
docker exec "$pg" pg_restore -U postgres --single-transaction -d restored /tmp/king.dump
elapsed=$((SECONDS - start))
sql restored <<'SQL'
BEGIN;
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM active_grant g JOIN principal p ON p.id=g.principal_id
                 JOIN environment e ON e.id=g.environment_id
                 WHERE p.subject='operator' AND e.slug='dev' AND e.base_url='https://dev.example.test') THEN
    RAISE EXCEPTION 'Restored administrator or environment missing';
  END IF;
  IF NOT EXISTS (SELECT FROM session s JOIN preview p ON p.session_id=s.id
                 WHERE s.token_hash=sha256('token') AND p.id_hash=sha256('preview')
                   AND s.revoked_at IS NULL AND p.used_at IS NULL
                   AND s.expires_at>now() AND p.expires_at>now()) THEN
    RAISE EXCEPTION 'Expected live session and preview before invalidation';
  END IF;
  DELETE FROM preview;
  DELETE FROM session;
  DELETE FROM login_transaction;
  IF EXISTS (SELECT FROM session) OR EXISTS (SELECT FROM preview) THEN
    RAISE EXCEPTION 'Old session or preview survived recovery';
  END IF;
END $$;
COMMIT;
SQL
after=$(sql restored -c "$audit")
if [[ -z "$before" || "$before" != "$after" ]]; then
  echo 'Restored audit history differs from backup' >&2
  exit 1
fi
echo "PASS pg_restore (${elapsed}s): administrator and environment restored, audit preserved, old session and preview invalidated"
