<h1 align="center">
  <br>
  <img src="assets/mapache.png" alt="Mapache Logo" width="100">
  <br>
  Mapache
  <br>
</h1>

<p align="center">Gaucho Racing's bespoke telemetry and data analytics platform.</p>

<div align="center">

[![build](https://github.com/Gaucho-Racing/Mapache/actions/workflows/build.yml/badge.svg)](https://github.com/Gaucho-Racing/Mapache/actions/workflows/build.yml)
![status: alpha](https://img.shields.io/badge/status-alpha-orange)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE.txt)

</div>

> [!WARNING]
> **This is Mapache v4, a ground-up rewrite, and it is in early alpha.** Nothing here is production ready. APIs, schemas, and module layout will change without notice, and breaking changes land on `main` regularly until the first tagged release.
>
> The production system that runs [mapache.gauchoracing.com](https://mapache.gauchoracing.com) today is v3, which now lives in [Gaucho-Racing/Mapache-Legacy](https://github.com/Gaucho-Racing/Mapache-Legacy). That repo only gets maintenance fixes; all new development happens here.

## What's here

v4 is just getting started. So far it has the shared foundation the services will build on:

| Path | What it is |
| --- | --- |
| [`pkg/`](pkg) | Shared Go module (`github.com/gaucho-racing/mapache/pkg`): domain models, ULID-based IDs, logging, and DB schema versioning |
| [`migrator/`](migrator) | Postgres migration runner built on [goose](https://github.com/pressly/goose). Migrations are never applied automatically |
| [`simulator/`](simulator) | Development telemetry generator and integration checks shared by Admin, the CLI and the end-to-end tests |

## Getting started

You need Go 1.26+ and Docker.

```sh
# Start Postgres
docker compose up -d postgres

# Check and apply migrations
docker compose run --rm migrator status
docker compose run --rm migrator up

# Run the tests (migrator tests need a database)
export TEST_DATABASE_URL="postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
go test ./pkg/... ./migrator/...
```

### Simulate vehicle telemetry locally

With the development stack running and seeded, open
[Admin → Simulator](http://localhost:10310/admin/simulator) and select
**Run integration checks**, or run `go run ./simulator -check` from the repo root.
This tests HTTP and MQTT ingestion, SQL, interpolation and aggregation on a
dedicated development vehicle. For manual testing, choose a live stream or
historical upload and select **Start simulation**. See the
[simulator guide](simulator/README.md) for offline fixtures and CI usage.

## Contributing

Branch off `main` as `gh-username/feature-name`, use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), and open a pull request into `main`. CI runs `gofmt`, `go vet`, and the tests against Postgres.

## License

Mapache is licensed under the [MIT License](LICENSE.txt).
