#!/usr/bin/env bash
# Brings up an isolated stack, migrates it, and runs the e2e suite against the
# gateway. Extra arguments go to `go test` (e.g. -run TestLogin -v).
#   --clean  tear the stack and its volume down afterwards
set -euo pipefail
cd "$(dirname "$0")/.."

clean=false
if [[ "${1:-}" == "--clean" ]]; then
  clean=true
  shift
fi

compose=(docker compose -p mapache-e2e -f docker-compose.yaml -f e2e/docker-compose.e2e.yaml)
if $clean; then
  trap '"${compose[@]}" down -v --remove-orphans' EXIT
fi

"${compose[@]}" up -d --wait postgres clickhouse valkey
"${compose[@]}" run --rm --build migrator up
"${compose[@]}" run --rm migrator -db clickhouse up
"${compose[@]}" up -d --build auth core ingest admin web kerbecs

base_url=http://localhost:20310
for path in /api/auth/ping /api/core/ping /api/ingest/ping /admin/ping /; do
  for attempt in $(seq 1 60); do
    curl -sf "$base_url$path" >/dev/null && break
    if [[ $attempt == 60 ]]; then
      echo "timed out waiting for $path" >&2
      "${compose[@]}" logs --tail 50
      exit 1
    fi
    sleep 1
  done
done

E2E_BASE_URL=$base_url \
E2E_DATABASE_URL="postgres://mapache:mapache@localhost:15432/mapache?sslmode=disable" \
E2E_CLICKHOUSE_URL="http://mapache:mapache@localhost:18123/?database=mapache" \
  go test -C e2e -count=1 "$@" ./...
