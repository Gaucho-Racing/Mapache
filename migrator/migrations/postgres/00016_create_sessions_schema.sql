-- +goose Up
CREATE SCHEMA sessions;

-- How a vehicle's sessions are detected. A NULL rule is turned off. Vehicles
-- without a row use the defaults below.
CREATE TABLE sessions.settings (
    vehicle_id          text             PRIMARY KEY CHECK (vehicle_id LIKE 'veh\_%'),
    org_id              text             NOT NULL CHECK (org_id LIKE 'org\_%'),
    gap_seconds         integer          CHECK (gap_seconds > 0),
    stationary_seconds  integer          CHECK (stationary_seconds > 0),
    stationary_meters   double precision NOT NULL CHECK (stationary_meters > 0),
    jump_meters         double precision CHECK (jump_meters > 0),
    min_seconds         integer          NOT NULL CHECK (min_seconds >= 0),
    updated_by          text             NOT NULL CHECK (updated_by LIKE 'ent\_%'),
    updated_at          timestamptz      NOT NULL DEFAULT now()
);

-- Inference owns inferred sessions until someone changes their times or
-- dismisses them; from then on (edited_at or dismissed_at set) it works
-- around them, as it does around manual ones.
CREATE TABLE sessions.sessions (
    id            text             PRIMARY KEY CHECK (id LIKE 'vss\_%'),
    org_id        text             NOT NULL CHECK (org_id LIKE 'org\_%'),
    vehicle_id    text             NOT NULL CHECK (vehicle_id LIKE 'veh\_%'),
    name          text             NOT NULL DEFAULT '' CHECK (length(name) <= 100),
    origin        text             NOT NULL CHECK (origin IN ('inferred', 'manual')),
    started_at    timestamptz      NOT NULL,
    ended_at      timestamptz      NOT NULL,
    distance_m    double precision CHECK (distance_m >= 0),
    max_speed     double precision,
    created_by    text             CHECK (created_by LIKE 'ent\_%'),
    edited_at     timestamptz,
    edited_by     text             CHECK (edited_by LIKE 'ent\_%'),
    dismissed_at  timestamptz,
    dismissed_by  text             CHECK (dismissed_by LIKE 'ent\_%'),
    created_at    timestamptz      NOT NULL DEFAULT now(),
    updated_at    timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT sessions_ends_after_start CHECK (ended_at > started_at),
    CONSTRAINT sessions_manual_has_creator CHECK (origin = 'inferred' OR created_by IS NOT NULL)
);

CREATE INDEX sessions_vehicle_started ON sessions.sessions (vehicle_id, started_at DESC);

-- +goose Down
DROP TABLE sessions.sessions;
DROP TABLE sessions.settings;
DROP SCHEMA sessions;
