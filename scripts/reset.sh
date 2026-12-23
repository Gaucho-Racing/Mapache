#!/usr/bin/env bash
# Wipes the local dev stack's data (Postgres, ClickHouse and Kafka volumes),
# migrates both databases, rebuilds the services and reseeds.
#   -y, --yes    skip the confirmation prompt
#   --no-seed    leave the databases empty after migrating
set -euo pipefail
cd "$(dirname "$0")/.."

confirm=true
seed=true
for arg in "$@"; do
  case $arg in
    -y | --yes) confirm=false ;;
    --no-seed) seed=false ;;
    *)
      echo "unknown argument: $arg" >&2
      exit 2
      ;;
  esac
done

if $confirm; then
  read -r -p "Delete all local Mapache data (Postgres, ClickHouse, Kafka)? [y/N] " answer
  [[ $answer =~ ^[Yy]$ ]] || exit 1
fi

docker compose down -v --remove-orphans
docker compose up -d --wait postgres clickhouse valkey
docker compose up -d emqx kafka
docker compose run --rm --build migrator up
docker compose run --rm migrator -db clickhouse up
docker compose up -d --build auth core ingest admin web kerbecs

base_url=http://localhost:10310
for path in /api/auth/ping /api/core/ping /api/ingest/ping /admin/ping /; do
  for attempt in $(seq 1 60); do
    curl -sf "$base_url$path" >/dev/null && break
    if [[ $attempt == 60 ]]; then
      echo "timed out waiting for $path" >&2
      docker compose logs --tail 50
      exit 1
    fi
    sleep 1
  done
done

if $seed; then
  scripts/seed.sh
else
  echo "Reset $base_url with empty databases."
fi
