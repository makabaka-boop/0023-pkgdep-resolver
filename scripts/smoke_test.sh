#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-8080}"
TMPDIR="$(mktemp -d)"
DB_PATH="$TMPDIR/app.db"
BIN="$TMPDIR/pkgdep"
PID=""

cleanup() {
  if [[ -n "$PID" ]] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR"
}
trap cleanup EXIT

echo "==> Building service..."
cd "$ROOT"
go build -o "$BIN" ./cmd/server

echo "==> Starting service on :$PORT (db=$DB_PATH)..."
DB_PATH="$DB_PATH" PORT="$PORT" "$BIN" &
PID=$!

echo "==> Waiting for /healthz..."
for i in $(seq 1 50); do
  if curl -fsS "http://localhost:$PORT/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

health="$(curl -fsS "http://localhost:$PORT/healthz")"
echo "healthz: $health"
echo "$health" | grep -q '"status":"ok"'

echo "==> Creating packages..."
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages" \
  -H 'Content-Type: application/json' -d '{"name":"libcore"}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages" \
  -H 'Content-Type: application/json' -d '{"name":"libnet"}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages" \
  -H 'Content-Type: application/json' -d '{"name":"app"}' >/dev/null

echo "==> Creating versions..."
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages/libcore/versions" \
  -H 'Content-Type: application/json' -d '{"version":"1.0.0","dependencies":[]}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages/libnet/versions" \
  -H 'Content-Type: application/json' -d '{"version":"2.0.0","dependencies":[{"to":"libcore","constraint":">=1.0.0","optional":false}]}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages/app/versions" \
  -H 'Content-Type: application/json' -d '{"version":"1.0.0","dependencies":[{"to":"libnet","constraint":"^2.0.0","optional":false}]}' >/dev/null

echo "==> Submitting resolution (expected resolved)..."
resp="$(curl -fsS -X POST "http://localhost:$PORT/api/v1/resolutions" \
  -H 'Content-Type: application/json' \
  -d '{"manifest":{"requirements":[{"name":"app","constraint":"^1.0.0"}]}}')"
echo "resolution: $resp"
req_id="$(echo "$resp" | sed -n 's/.*"request_id":\([0-9]*\).*/\1/p')"
echo "request_id=$req_id"

echo "==> Checking result..."
result="$(curl -fsS "http://localhost:$PORT/api/v1/resolutions/$req_id")"
echo "$result"
echo "$result" | grep -q '"resolved"'

echo "==> Verifying idempotency (same manifest returns same id)..."
resp2="$(curl -fsS -X POST "http://localhost:$PORT/api/v1/resolutions" \
  -H 'Content-Type: application/json' \
  -d '{"manifest":{"requirements":[{"name":"app","constraint":"^1.0.0"}]}}')"
req_id2="$(echo "$resp2" | sed -n 's/.*"request_id":\([0-9]*\).*/\1/p')"
if [[ "$req_id" != "$req_id2" ]]; then
  echo "ERROR: idempotency failed ($req_id != $req_id2)"
  exit 1
fi
echo "idempotency OK (same request_id=$req_id2)"

echo "==> Creating conflict scenario..."
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages" \
  -H 'Content-Type: application/json' -d '{"name":"libx"}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages" \
  -H 'Content-Type: application/json' -d '{"name":"liby"}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages/libx/versions" \
  -H 'Content-Type: application/json' -d '{"version":"1.0.0","dependencies":[]}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/packages/liby/versions" \
  -H 'Content-Type: application/json' -d '{"version":"1.0.0","dependencies":[]}' >/dev/null
curl -fsS -X POST "http://localhost:$PORT/api/v1/conflicts" \
  -H 'Content-Type: application/json' -d '{"package_a":"libx","package_b":"liby","reason":"mutual exclusion"}' >/dev/null

echo "==> Submitting conflicting resolution (expected conflicted)..."
conf="$(curl -fsS -X POST "http://localhost:$PORT/api/v1/resolutions" \
  -H 'Content-Type: application/json' \
  -d '{"manifest":{"requirements":[{"name":"libx","constraint":"^1.0.0"},{"name":"liby","constraint":"^1.0.0"}]}}')"
echo "conflict resolution: $conf"
conf_id="$(echo "$conf" | sed -n 's/.*"request_id":\([0-9]*\).*/\1/p')"
conf_res="$(curl -fsS "http://localhost:$PORT/api/v1/resolutions/$conf_id")"
echo "$conf_res"
echo "$conf_res" | grep -q '"conflicted"'
echo "$conf_res" | grep -q 'conflict_with'

echo "==> Smoke test passed."
