# Local telemetry simulator and integration checks

Streaming and uploading require a running, migrated development stack.
The simulator uses the `admin@example.com` account and
`mapache-development` organization created by `scripts/seed.sh`. On a fresh stack,
seed once before starting. Rerunning the seed script resets the sample users' roles.

## Check the integration

In [Admin → Simulator](http://localhost:10310/admin/simulator), select **Run
integration checks**. The suite uses a dedicated **GR26 Integration Checks**
vehicle (`gr26-check`) and logger. It runs independently of the manual form
settings. Admin and the CLI share the same checks.

| Check | Expected result |
| --- | --- |
| HTTP ingest | Two 66-second laps at 10 Hz produce 18,512 accepted readings. |
| SQL | The query API returns the expected counts for all 15 signals, filtered by the new upload ID. |
| Metrics at 100 ms | Two five-second speed gaps, linear interpolation, two 150 A spikes, 1 Hz temperature and the lap counter match the expected buckets. |
| One-second aggregation | Each spike adds 15 A to its one-second average. All other averages match the reference. |
| MQTT delivery | A two-second stream produces 220 readings. The suite polls SQL for up to 10 seconds to verify storage for the test device and time window. |

Use **Inspect upload** to open the historical signals in Queries or **Download
JSON** to keep the report. Starting another run or restarting Admin clears the
in-memory report. Readings persist and later uploads can replace matching
timestamps. Run checks serially on a given stack.

From the repository root with Go 1.27, use

```sh
go run ./simulator -check
go run ./simulator -check -json > report.json
```

The command exits nonzero on failure. The JSON includes a pass flag, individual
results, the historical time window, upload ID and reading count. A failed
upload skips the dependent historical checks. The local suite has a one-minute
timeout. Use `-e2e` for a separately seeded test stack.

For CI, the repository's end-to-end suite creates its own user, organization,
vehicle and logger without seeding. Run just this test with

```sh
scripts/e2e.sh -run '^TestSimulatorIntegration$' -v
```

This uses the local e2e ports 20310 and 11883. The test skips custom endpoints.

## Export an offline fixture

Generate a repeatable JSON request body for `POST /api/ingest/signals` without
connecting to any service or creating credentials.

```sh
go run ./simulator -fixture 2026-10-13T12:00:00Z -scenario query -hz 10 > lap.json
```

The timestamp sets the first reading. The default duration is one 66-second lap
with 9,256 readings for this scenario and rate. Use `-duration` for runs up to
20 minutes. When replaying a fixture, use a time window accepted by ingest.

## Run from Admin

Open [Admin → Simulator](http://localhost:10310/admin/simulator). If the running
stack predates this page, rebuild just Admin with
`docker compose up -d --no-deps --build admin`. The local Compose build enables
the simulator with the `devsim` build tag and `ENV=DEV`. Standard Admin builds
exclude the simulator routes and engine.

1. Choose **Live stream** for incoming MQTT telemetry or **Historical upload**
   to load up to seven days of driving through the HTTP ingest API.
2. Choose **Practice** or **Query testing**, a sample rate and a duration.
   For two repeatable query laps, use **Query testing**, **10 Hz** and `132s`.
3. Select **Start simulation**. Once readings arrive, use **Open Queries** to
   compare the signals or **Sessions** to check session detection.

Admin runs one simulation at a time. You can leave the page and come back to
see progress or select **Stop simulation**. Live runs last 1 second to 4 hours.
Restarting Admin ends the run and resets its status. Stored readings remain.
Manual runs from the CLI and Admin share **GR26 Simulator**, so avoid
overlapping their runs.

## Run from the command line

Run these commands from the repository root with Go 1.27. To try it offline,
run `go run ./simulator -preview -scenario query`. This prints the reading
count, range, and longest spacing for each channel in one lap. It opens no
connections and creates no credentials.

```sh
# Stream until Ctrl+C
go run ./simulator

# Stream for two minutes
go run ./simulator -duration 2m

# Upload one ten-minute practice run per day for the last three days
go run ./simulator -history 3

# Upload a single five-minute practice run
go run ./simulator -history 1 -duration 5m
```

Sign in at [localhost](http://localhost:10310/login) and open the Queries link
printed by the command. The default practice scenario shows speed in km/h,
with throttle and braking as percentages. To see older sessions, select the
**7d** range or visit [Sessions](http://localhost:10310/mapache-development/gr26-sim/sessions).
Session detection runs asynchronously and requires at least a minute of driving
with the default settings.

## Test queries with known events

```sh
# Stream two laps at 20 Hz
go run ./simulator -scenario query -hz 20 -duration 132s

# Upload two laps at 10 Hz as one historical session
go run ./simulator -scenario query -history 1 -duration 132s
```

Both scenarios accept `-hz` values of 1, 2, 5, 10, 20, 25, and 50. The default
is 10. The query scenario repeats a 66-second lap and keeps all 11 original
channels as references. Each lap adds four channels with predictable behavior.

| Channel | Expected behavior |
| --- | --- |
| `sim.lap` | Starts at 1 and increments every 66 seconds. |
| `sim.speed` | Matches `phone.gps.speed` in m/s, with no readings from second 15 up to second 20 of each lap. |
| `sim.pack_current` | Matches `bcu.pack_current` except for a single sample 150 A higher at second 35 of each lap. |
| `sim.motor_temp` | Samples `inverter.motor_temp` once per second, at every logger rate. |

At 10 Hz, expect 660 reference speed readings, 610 sensor speed readings,
and 66 slow temperature readings per lap. The last speed reading before a gap
and the first after it are 5.1 seconds apart.

In **Queries**, try these expressions with a one-second interval.

- Compare `sim.speed`, `fill(sim.speed, linear)`, and `phone.gps.speed` across a dropout.
- Compare `max:sim.pack_current` with `sim.pack_current` to see how averaging reduces a short peak.
- Switch to 100 ms to compare `sim.motor_temp` with `inverter.motor_temp`.

The two scenarios share the GR26 Simulator vehicle. Use separate time windows
when comparing scenarios or rates. Historical uploads covering the same time
can replace readings at matching timestamps and leave earlier readings in gaps.
Add `-offset 1h` to move a second historical upload one hour earlier. The
offset is relative to the default historical window and can be up to 23 hours.

## What gets written

The first run creates **GR26 Simulator** (`gr26-sim`) and a custom logger in
**Mapache Development** through the core API. Further runs reuse the connection.
Live mode sends MQTT messages with QoS 1 and listens for ingest errors.
If the broker falls behind, the simulator groups overdue samples in batches
of up to one second. The printed count covers samples acknowledged by the broker.
Pressing Ctrl+C stops future messages. Stored readings and the vehicle
remain available to the normal query service.

Historical mode posts one batch per day to `/api/ingest/signals` and checks
the accepted count. Choose 1–7 days and 1–20 minutes per run. The most recent
run ends at a UTC half-hour boundary at least 11 minutes ago, leaving room for
the session detector to separate it from a new live run. Repeating a batch with
the same end time and duration reuses its timestamps.

| Channels | Units |
| --- | --- |
| `phone.gps.latitude`, `phone.gps.longitude`, `phone.gps.course` | degrees |
| `phone.gps.altitude`, `phone.gps.speed` | m, m/s |
| `vdm.throttle`, `vdm.brake` | % |
| `inverter.motor_rpm`, `inverter.motor_temp` | rpm, °C |
| `bcu.pack_voltage`, `bcu.pack_current` | V, A (negative during regeneration) |

The default universal mappings expose GPS as `mapache.speed` and
`mapache.location.*`. To check the data in Queries, switch to SQL, choose
a range covering the run, and try

```sql
SELECT ts, bcu.pack_current AS amps, bcu.pack_voltage AS volts
FROM signals
ORDER BY ts DESC
LIMIT 100
```

## Local scope and recovery

Simulations start only on request and do not modify the default seed.
Admin in local Compose connects to `kerbecs:10310` and `emqx:1883`. It stores
its own logger key in the `adminconfig` volume. If that key is lost, disconnect
**GR26 admin simulator logger** from **GR26 Simulator** in Devices, then start
a new run to reconnect it.

The CLI connects only to loopback. It uses ports 10310 and 1883, or
20310 and 11883 with `-e2e` for a separately seeded end-to-end stack. It
stores its device key in
`mapache-simulator/<gateway-port>.key` under the OS user configuration
directory, with owner-only permissions. If the file is lost, stop any running
simulator and pass `-rotate-key` once. This invalidates the previous key
for that simulator connection. Integration check keys use the same locations
with `check-` or `admin-check-` before the port. For a lost CLI check key,
use `-check -rotate-key`. For a lost Admin check key, disconnect **GR26 admin
simulator logger (checks)** from **GR26 Integration Checks** and rerun the checks.

Run `go test -race ./simulator/...` to check the driving model, sampling
rates, query events, MQTT delivery, uploads, and key reuse with local test
servers and no running Mapache stack. Use `go test -race -tags devsim ./admin/...`
to test Admin's run lifecycle and routes.
