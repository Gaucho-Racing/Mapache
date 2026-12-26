-- +goose Up
CREATE SCHEMA signals;

-- A vehicle without a row for a universal signal uses the catalog's default
-- source. Values read through a mapping are source * scale + "offset".
CREATE TABLE signals.mappings (
    vehicle_id  text             NOT NULL CHECK (vehicle_id LIKE 'veh\_%'),
    universal   text             NOT NULL CHECK (universal LIKE 'mapache.%'),
    org_id      text             NOT NULL CHECK (org_id LIKE 'org\_%'),
    source      text             NOT NULL CHECK (source <> '' AND source NOT LIKE 'mapache.%'),
    scale       double precision NOT NULL DEFAULT 1 CHECK (scale <> 0),
    "offset"    double precision NOT NULL DEFAULT 0,
    updated_by  text             NOT NULL CHECK (updated_by LIKE 'ent\_%'),
    updated_at  timestamptz      NOT NULL DEFAULT now(),
    PRIMARY KEY (vehicle_id, universal)
);

CREATE INDEX mappings_org ON signals.mappings (org_id);

-- +goose Down
DROP TABLE signals.mappings;
DROP SCHEMA signals;
