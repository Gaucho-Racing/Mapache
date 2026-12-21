# Mapache v4

Gaucho Racing's telemetry platform, rewritten from scratch. Pre-release alpha: breaking changes are fine and expected until the first `v*` tag. v3 lives in Gaucho-Racing/Mapache-Legacy and gets no new work.

## Layout

A Go workspace (`go.work`, Go 1.27). Every directory below is its own module; services depend on `pkg` through `replace ../pkg`.

| Module | Role |
| --- | --- |
| `pkg/` | Shared code: `model` (gorm structs for every table), `id` (prefixed ULIDs), `authtoken` (access token claims, parsing and the JWKS `Verifier` other services use), `apikey` (the API key format), `signal` (validation rules for the `signal` table, shared by every write path), `ratelimit` (the rate limit registry and defaults), `permission` (the permission catalog), `dbversion` (schema version checks), `logger` |
| `migrator/` | goose CLI and the only owner of every schema. SQL lives in `migrator/migrations/postgres/` and `migrator/migrations/clickhouse/`; `-db clickhouse` selects ClickHouse |
| `auth/` | Authentication only: register, login, refresh, logout, password change, API key exchange and introspection, JWKS. No profile data |
| `core/` | The control plane API: user profiles, organizations, roles, members, invites, vehicles and devices. Verifies access tokens with auth's JWKS |
| `ingest/` | Signals into ClickHouse: batch uploads over HTTP and device messages over MQTT through EMQX. No Postgres: it asks auth and core who a credential belongs to, and keeps rate limit state in Valkey |
| `admin/` | Internal admin UI. Reads and writes every table directly with SQL, renders server-side HTML, and runs migrations for both databases by importing `migrator/migrate`. ClickHouse is optional (`CLICKHOUSE_URL`) and only gets stats, never row browsing |
| `e2e/` | Black-box test suite run against the full stack |
| `web/` | The web app: React + Vite + TypeScript, TanStack Router (file-based routes in `src/routes`), Tailwind v4 and shadcn/ui. Built to static files and served by nginx. Not part of the Go workspace |

Each service follows the same shape: `main.go`, `config/` (env vars as package vars), `database/`, `service/` (business logic, no gin), `api/` (gin handlers and routes).

`kerbecs.yaml` is the gateway config. Clients only ever talk to kerbecs:
- `/api/auth/*` → auth, with `/api` stripped and JSON wrapped in the kerbecs envelope
- `/api/auth/jwks.json` → auth, passthrough (JWKS must stay a bare key set)
- `/api/core/*` → core, with `/api` stripped and JSON wrapped in the kerbecs envelope
- `/api/ingest/*` → ingest, with `/api` stripped and JSON wrapped in the kerbecs envelope
- `/admin`, `/admin/*` → admin, with `/admin` stripped, passthrough
- `/`, `/*` → web, passthrough. This catch-all must stay the last route

Services never include their gateway mount in their own routes. Service-to-service routes live under `/internal/…`, outside the service's own prefix, so kerbecs never forwards to them; nothing outside the cluster network may reach them. Admin's routes live at `/`, and `BASE_PATH` only prefixes the links it generates. In production admin will be served from its own host.

## Domain rules

- **IDs** come from `pkg/id`: `<prefix>_<ulid>`. Prefixes: `ent` entity, `ses` session, `aev` auth event, `mpat` access token jti, `mprt` refresh token, `mpk` API key, `org` organization, `rol` role, `inv` invite, `veh` vehicle, `upl` signal upload. Tables enforce the prefix with a `CHECK`. Reference people by entity ID; user profiles are keyed by it rather than having their own ID.
- **Entities** (`auth.entities`) are users, service accounts or devices. Every entity has a unique `citext` email; non-users get a synthetic one (devices use `<ent id>@devices.<AUTH_ISSUER host>`, e.g. `@devices.mapache-development.racing`). Only users can have password credentials, enforced by a composite foreign key on `(entity_id, entity_type)`.
- **Access tokens** are EdDSA JWTs with header `typ: at+jwt` (RFC 9068), 15 minutes, never stored. Verifiers must reject any other `typ`. Claims: `iss` (`AUTH_ISSUER`), `sub=<ent_ id>`, `aud=[mapache]`, `type` (`user` | `service_account` | `device`), `sid` (user sessions only), `key` (the API key, on tokens exchanged from one), `iat`, `nbf`, `exp`, `jti=mpat_…`. Verifiers use the JWKS and the constants in `pkg/authtoken`.
- **Token responses** from login and refresh follow the OAuth 2.0 shape: `access_token`, `token_type`, `expires_in`, `refresh_token`, plus `refresh_expires_at` (the absolute session end) and `session_id`.
- **Sessions** (`auth.sessions`) are first-class and last at most 7 days from login. Refresh never extends them.
- **Refresh tokens** are opaque `mprt_<ulid>.<secret>` strings. Only a SHA-256 hash is stored, and each token is single use. Presenting a used token revokes the whole session with reason `reuse`.
- **API keys** (`auth.api_keys`) are opaque `mpk_<ulid>.<secret>` strings for devices and service accounts, never users. Only a SHA-256 hash is stored (`pkg/apikey` holds the format). `POST /auth/token` exchanges one for an access token without a session or refresh token; clients exchange again when it expires. Ingest also accepts a raw key directly and checks it through auth's internal introspection, which records no auth events and touches `last_used_at` at most once a minute. Keys can expire and are revoked with `revoked_at` + `revoked_by`; a revoked key stops new tokens immediately, but tokens already issued last until they expire.
- **Revocation** always sets `revoked_at` + `revoked_reason` (`logout`, `reuse`, `password_change`, `disabled`, `admin`) and writes exactly one `session_revoked` auth event. Route any new revocation path through the same pattern.
- **Control plane vs data plane:** the `core` Postgres schema owns low-volume config that describes what exists: user profiles (`core.users`), organizations, memberships, invites, vehicles, and later CAN DB versions. Telemetry written at data rate belongs to separate data-plane services, never `core`. Credentials, sessions and tokens stay in `auth`.
- **Memberships** place an entity in an organization; a service account belongs to exactly one organization.
- **Roles** are per-organization, user-facing bundles of permissions, and a member can hold any number of them. Access is always evaluated against the union of permissions across a member's roles, never against role names. Permission keys come from the catalog in `pkg/permission` and are validated by core, not by the database. Nobody can create, edit, grant, revoke or remove a role or member carrying permissions they do not hold themselves, and only Owner holders can grant or take away Owner. Each organization has one `system` role (Owner) that implicitly grants every permission and cannot be edited or deleted; keeping at least one member with it is enforced in application code. Invites carry the roles they grant.
- **Invites** are accepted by presenting a secret token, of which only a SHA-256 hash is stored, never by matching email (auth does not verify emails). An organization has at most one pending invite per email; accepting or revoking one records it rather than deleting it.
- **Signals** (ClickHouse `signal`) are the data-plane contract, written by our own ingest and by teams' custom ingest services alike, so changing a column is a breaking API change. One row is one reading: `(vehicle_id, name, ts, value)` plus attribution. `value` is always a finite Float64 (booleans 0/1, enums as integers with labels kept elsewhere); text never goes in this table. `ts` is the device's clock in microseconds, and anything before 2000 is rejected. Names are lowercase dotted paths (`inverter.motor_temp`). The table is a `ReplacingMergeTree` keyed on `(org_id, vehicle_id, name, ts)`, so rewriting a reading replaces it, last ingest wins; merges are eventual, so reads that must not see both copies use `FINAL` or `argMax(value, ingested_at)`.
- **Signal attribution** is set by ingest from the credential, never trusted from the client, except an optional `can_schema_id`. `org_id` and `vehicle_id` come from the key's connection (vehicles never change organization), `device_id` is the device's entity ID (empty for readings no device produced), `uploader_id` is the caller's entity, and `upload_id` (`upl_…`) is one per request. Names for devices live in core, so the UI looks them up by ID. Rebuilding signals from CAN frames only replaces rows with a `can_schema_id`, so readings sent by custom ingest survive. Readers always filter on `org_id` as well as `vehicle_id`.
- **Vehicles** (`core.vehicles`) belong to one organization forever: nothing moves one between organizations, because telemetry rows copy its `org_id`. Slugs are unique per organization, not globally, and may be renamed since telemetry keys on the ID. There is no hard delete, because core cannot remove a vehicle's ClickHouse rows; vehicles are archived instead, and an archived vehicle rejects edits until it is unarchived. Any member can read every vehicle; `vehicles.manage` creates, edits and archives them.
- **Devices** (`core.devices`) are uploaders owned by one organization, of one `kind`: `mobile` (a phone running the official Mapache Mobile app), `tcm` (our own telemetry hardware) or `custom` (any third-party device). Only `custom` devices can be created until mobile and TCM pairing exist. Each is a `device` entity, so uploads attribute to it, and it authenticates only with API keys. A device connects to any number of the organization's vehicles (`core.device_vehicles`), and each connection has its own key, so a key only ever uploads for one vehicle; the token's `key` claim tells ingest which connection it came from. Devices are never members and get no roles. `devices.manage` adds, renames and disables devices, connects and disconnects them, and replaces keys; archived vehicles reject new connections and keys, but disconnecting always works. Disabling sets `disabled_at` on the entity and stops every key. Deleting an organization disables its devices and revokes their keys, since their entities outlive it.
- **Ingest over HTTP** is for batch uploads only; realtime goes over MQTT. `POST /api/ingest/signals` takes `{"signals": [{"name", "ts", "value"}]}` (`ts` in Unix microseconds), optionally gzip or zstd, with a device's raw key or its access token; user tokens are refused until `signals.write` exists. A key resolves to exactly one vehicle, so a body can never pick one. Well-formed readings that break the contract are rejected one by one and reported by index while the rest are stored; only an unusable request fails whole. Inserts go to ClickHouse synchronously in blocks; a failure partway returns 503 and the client retries the whole upload, which is safe because the table replaces rows with the same key. Credential lookups are cached for `INGEST_CACHE_TTL` (30s), so revoking, disabling, archiving or disconnecting takes effect within it.
- **Ingest over MQTT** runs through one EMQX node (single node is free under its license; clustering is not). A device connects with its key ID as the username, the whole key as the password and a client ID that is the key ID or starts with `<key_id>-` (ingest's own clients use `ingest-…`), since EMQX hands a session to whoever reconnects with its client ID; EMQX asks ingest (`POST /internal/mqtt/auth`), which returns the client's ACL: publish to `ingest/<key_id>/signals`, subscribe to `ingest/<key_id>/errors`, nothing else, never retained. Because only that key can publish to its topic, ingest attributes each message by the key ID in the topic, rechecking the key, device and vehicle through the credential cache, so revoking or replacing a key drops its messages within the TTL even while the client stays connected. Payloads are the same `{"signals": [...]}` JSON as HTTP. Ingest replicas share the subscription `$share/ingest/ingest/+/signals` at QoS 1 with manual acks, batch messages into one insert, and ack only after it succeeds, retrying ClickHouse and core outages instead of dropping; their 30-second sessions let EMQX hand unacked messages to another replica. They connect to EMQX's internal listener (1884), whose zone raises the in-flight window so batches fit. A broker acks the publisher before ingest sees a message, so rejections, malformed messages and rate-limit drops are reported on the key's errors topic, echoing the message's correlation data.
- **Rate limits** are declared once in the `pkg/ratelimit` registry, each with a key named `<service>.<path>.<scope>.<what>` (`ingest.http.key.signal_count`), so each ingest path such as HTTP or a future MQTT path gets its own limits, a scope (`key` or `org`), a kind (`rate`: a token bucket of `burst` refilled at `per_minute`; `concurrency`: at most `burst` at once) and a default. Organizations can override any of them (`core.org_rate_limits`), edited only from admin (the org page or the Rate limits page); limit keys are validated against the registry by the services, not the database. Core sends ingest the org's effective limits with the key's connection, so a change applies within the cache TTL. Add a new limit to the registry rather than hard-coding one.
- **Ingest enforces** them in Valkey with Lua scripts on the server's clock, so every replica shares them: requests per key, signals per key and per org over HTTP, messages per key and signals per key and per org over MQTT (signals charged together and all-or-nothing before anything is written, so a 429 stores nothing) and concurrent uploads per key. An upload with more signals than a burst gets a 413. If Valkey is unreachable ingest admits uploads and logs a warning rather than refusing telemetry; its own per-instance cap on uploads in flight (`INGEST_MAX_CONCURRENT_UPLOADS`) still bounds memory. 429s and 503s carry `Retry-After`.
- Secrets (`hash`, `token_hash`) never serialize. Model fields holding them are tagged `json:"-"`.

## Web design language

A clean dashboard with racing details: calm, rounded panels carrying motorsport content (timing strip, sector colors, instruments). The vehicle dashboard (`web/src/routes/_app/$org/$vehicle/dashboard.tsx`) is the reference; tokens live in `web/src/index.css`.

- **Themes:** dark by default, plus light and system, via `ThemeProvider` in `src/lib/theme.tsx`. The landing page and the sign-in flow (`/login`, `/register`, `/welcome`) are always dark: they call `useForceDark()`, and the boot script in `index.html` lists the same paths. Admin keeps its own theme (`mapache-admin-theme`) so the two never affect each other. Every color is a CSS variable defined for both `:root` and `.dark`; never hard-code hex in components.
- **Surfaces:** page (`bg-background`) → `panel` → `panel-raised` (popovers, inputs, inset boxes). Corners use the radius tokens (`rounded-lg`, `rounded-xl`); groups of stats are cells in a `gap-px overflow-hidden rounded-lg border bg-border` grid.
- **Panels:** wrap dashboard content in `components/hud/panel.tsx`: a sentence-case title, an optional mono channel (`BCU · 10 Hz`) and meta on the right.
- **Type:** Inter for UI and copy; Geist Mono for channel names, timestamps, timing values and numeric tables; Chakra Petch (`font-display`) only for large numeric readouts and the "Mapache" wordmark (bold, mixed case, sized to the logo height). Numbers that change or align use `tabular-nums`. Labels are sentence case, not uppercase.
- **Accent:** `hud` (brand magenta) is the single UI accent for the active nav item, focus, crosshairs and the live car marker. The GR pink→purple gradient is for brand moments only (the Mapache logo itself, the hero headline) and is never a data color.
- **Timing:** `timing-best` (purple), `timing-personal` (green), `timing-slower` (yellow) follow the motorsport convention for laps and sectors, via `components/hud/timing.tsx`, always next to the time itself plus a legend.
- **Chart series:** `series-1` to `series-4`, assigned in that order and never cycled; past four, fold into "Other" or split the chart. Validated for color-vision deficiency in both themes; re-validate if it changes.
- **Status:** `status-good|warning|serious|critical` are reserved for state and always ship with an icon and a text label (`components/dashboard/status.tsx`). The shift-light strip reuses them as an instrument convention.
- **Magnitude:** heatmaps use the single-hue sequential ramp `--seq-1` (low) to `--seq-7` (high).
- **Charts** (`components/charts/`): one y-axis per chart, stacking charts that share an x axis with a synced crosshair (`hover`/`onHover`); 2px lines; hairline gridlines; a legend whenever there are two or more series; hover readouts. Text never uses the series color.
- **Instruments** (`components/hud/instruments.tsx`): shift lights, pedal bars, segment meters, traction circle and readouts. Reuse them rather than restyling ad hoc.
- **Layout:** app pages live under the `_app` layout (collapsible shadcn sidebar plus inset). Every page starts with `components/app/page-header.tsx` (sidebar trigger, breadcrumb, page actions); then one row of filters above the content they scope.
- **URL scope:** every app page lives under the org slug, `/$org/…`; org pages are `/$org/vehicles`, `/$org/devices` and `/$org/settings`, and pages about one car are `/$org/$vehicle/…` (dashboard, live, sessions, signals, queries). Read them with `useOrg()` and `useVehicle()` (`useCurrentVehicle()` under `/$org/$vehicle`), never from local state, and switch with `<Link to="." params={(prev) => ({ ...prev, … })}>` so you stay on the same page. Only `/account` and the signed-out pages (`/login`, `/register`, `/welcome`, `/invite`) sit outside an org. `/app` redirects to the last org used, and an org lands on its newest active vehicle's dashboard, or `/$org/vehicles` when it has none. Vehicles come only from core; the telemetry pages under `/$org/$vehicle` still render shared placeholder data from `src/mocks/` that is the same for every car, so never key mock data by vehicle.
- **Auth and data:** `src/lib/session.ts` keeps the token pair in localStorage and refreshes under a Web Lock, rereading storage first, because refresh tokens are single use and two tabs refreshing at once would revoke the session. Call services through `request()` in `src/lib/api.ts`, which adds the bearer token, retries once on 401 and unwraps the kerbecs envelope. Server state goes through TanStack Query, with core's endpoints, query keys and mutations in `src/lib/core.ts`. The `_app` route guards everything signed in; never render `<Navigate>` from a layout, since it re-navigates on every render, and rerun the guard with `router.invalidate()` instead.
- **Copy:** app text describes the product, never storage: say "signals collected", not "rows in signal", and never name tables, columns or databases. The Queries page is the exception, since its tables are the query surface.
- **Permissions in the UI:** hide or disable controls with `useAccess(org.id)`, whose `can` and `canGrant` mirror core's rules. Core still enforces them, so show its error when it refuses.

## Database and migrations

- ClickHouse 26.8 (LTS) holds telemetry. Its migrations start with `-- +goose NO TRANSACTION`, create tables unqualified so they land in the database named by `CLICKHOUSE_URL`, and have no database-side migration lock: admin serializes its own runs, but a CLI run can still race one, so apply them from one place at a time. Enforce the contract with `CONSTRAINT … CHECK` as Postgres tables do.
- Postgres 17 with gorm + pgx. Never use `AutoMigrate`. Schema changes are always a new goose migration in `migrator/`, with the matching `pkg/model` struct updated in the same change.
- Migrations are applied by hand, never by a service on boot: either the migrator CLI or the admin Databases page, which share the same goose provider and advisory lock. Each service declares `config.SchemaVersion` and its `/<service>/ping` returns 503 until the database reaches it, so bump it when a service starts depending on a new migration. Admin is the exception: its ping only checks the Postgres connection, so it stays reachable to run migrations, and it shows a banner for each database whose schema is behind (`config.SchemaVersion`, `config.ClickHouseSchemaVersion`). An unreachable ClickHouse never breaks admin; its card reports the error.
- Until the first tagged release, existing migrations may be edited in place. Reset a local database with `DROP SCHEMA auth CASCADE; DELETE FROM goose_db_version WHERE version_id > 0;` then `migrator up`.
- In gorm raw SQL with named parameters, cast with `CAST(@x AS text)`. `@x::text` breaks named-parameter parsing.

## Configuration

- Env vars are read in each service's `config` package. Shared ones: `ENV` (`PROD` switches to JSON logs and gin release mode), `PORT`, `DATABASE_URL`, `CLICKHOUSE_URL` (`clickhouse://user:pass@host:9000/db`).
- URLs for calling another service are named `<SERVICE>_SERVICE_URL`, e.g. `AUTH_SERVICE_URL`, `CORE_SERVICE_URL`.
- `INGEST_MQTT_URL` (`mqtt://emqx:1884`) turns on MQTT ingest, and `INGEST_MQTT_PASSWORD` (16+ characters) is what ingest's own subscriber presents; ingest also answers EMQX's auth hook, so no other service holds it. EMQX's config lives in `emqx/emqx.conf`, mounted read-only so dashboard edits cannot override it.
- `VALKEY_URL` (`redis://host:6379/0`) holds ingest's shared rate limit state; nothing in Valkey needs to survive a restart. Admin reads it, optionally, to show how much of each limit an org is using; admin only reads that state and never writes it, and its org page still renders when Valkey is unreachable. Valkey key names come from `ratelimit.StateKey` on both sides. Ingest also reads `INGEST_CACHE_TTL` (lowered to 1s in the e2e stack) and `INGEST_MAX_CONCURRENT_UPLOADS`. Rate limits themselves are not env vars: change defaults in the registry and per-org values in admin.
- Auth signs with `AUTH_SIGNING_KEY`, a base64 Ed25519 seed (`openssl rand -base64 32`).
- `AUTH_ISSUER` is the access token `iss`, set to the same value on auth and every service that verifies tokens. Required when `ENV=PROD`; otherwise it defaults to the dev issuer, `https://mapache-development.racing`.

## Testing

Mapache tests behavior end to end. Do not add unit tests to services or `pkg`. The only exception is `migrator/migrate`, which runs migrations up and down and checks models against the real schema (it needs `TEST_DATABASE_URL`, and `TEST_CLICKHOUSE_URL` for ClickHouse).

New behavior gets coverage in `e2e/`:
- Tests call the gateway exactly as a client would, through `call`/`postForm`, and unwrap the envelope with `decode`.
- Tests that need small rate limits set them per org through admin's form (`setRateLimit`), never through env vars.
- Reading Postgres directly is only for asserting state the API does not expose (revocation reasons, events) or for setup the API cannot do (forcing an expiry). Uploaded signals are checked by querying ClickHouse over its HTTP interface (`queryClickHouse`), since nothing reads them back through an API yet.
- Every test creates its own users with `registerUser`, so tests are independent and can rerun against a stack that was left up.

Run it with `scripts/e2e.sh`. It starts an isolated `mapache-e2e` compose project (gateway on `localhost:20310`, Postgres on `localhost:15432`, ClickHouse HTTP on `localhost:18123`, MQTT on `localhost:11883`), applies migrations, waits for ingest's MQTT subscription, and runs `go test` in `e2e/`. Extra args go to `go test`, and `--clean` tears the stack and its volume down afterwards.

## Local development

```sh
docker compose up -d postgres clickhouse valkey emqx
docker compose run --rm --build migrator up
docker compose run --rm migrator -db clickhouse up
docker compose up -d --build auth core ingest admin web kerbecs
```

Then `scripts/seed.sh` fills the stack through the gateway with dev data, all with the password `password`: `admin@example.com` owns the Mapache Development and Apex GP F1 organizations, and a few teammates cover the other cases (an admin in two orgs, combined roles, a plain member, a user with no profile or orgs, a pending invite). No vehicles are seeded; add them through the app. The script prints the full list. It is safe to rerun; extend it as features land rather than inserting rows with SQL.

Gateway: `http://localhost:10310` (admin UI at `/admin/`). Restart kerbecs after editing `kerbecs.yaml`. Devices publish over MQTT to `localhost:1883`; EMQX's dashboard is at `http://localhost:18083`.

## Before pushing

For every Go module touched: `gofmt -l .` must print nothing, `go vet ./...` must pass. For `web/`: `npm run check`, `npm run lint` and `npm run build` must pass, and `src/routeTree.gen.ts` (generated by the router plugin) is committed. Run `scripts/e2e.sh --clean` for any change to a service, `pkg`, migrations or `kerbecs.yaml`. CI runs one workflow per module plus `e2e.yml`, and `build.yml` waits on all of them.

## Conventions

- Work happens on `<gh-username>/<feature>` branches merged through PRs to `main`.
- Conventional Commits. PR descriptions are a plain bullet list of changes.
- Keep comments rare and only for non-obvious reasoning.
- Dockerfiles build from the repo root with `GOWORK=off`, copying only `pkg` and the service's module.
- `web/.npmrc` pins the public npm registry so lockfiles never reference a private mirror.
- In docker compose, `web` runs the Vite dev server with `web/` mounted, so edits hot-reload through the gateway. The e2e stack and CI build the production nginx image (the Dockerfile's final `prod` stage). Running `npm run dev` in `web/` directly also works; it proxies `/api` to the gateway on `localhost:10310`.
