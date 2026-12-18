-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE signal (
    org_id        LowCardinality(String),
    vehicle_id    LowCardinality(String),
    name          LowCardinality(String),
    ts            DateTime64(6, 'UTC') CODEC(DoubleDelta, ZSTD(1)),
    value         Float64 CODEC(Gorilla, ZSTD(1)),
    device_id     LowCardinality(String),
    uploader_id   LowCardinality(String),
    can_schema_id LowCardinality(String) DEFAULT '',
    upload_id     String CODEC(ZSTD(1)),
    ingested_at   DateTime64(6, 'UTC') DEFAULT now64(6) CODEC(DoubleDelta, ZSTD(1)),

    CONSTRAINT org_id_prefix      CHECK startsWith(org_id, 'org_'),
    CONSTRAINT vehicle_id_prefix  CHECK startsWith(vehicle_id, 'veh_'),
    CONSTRAINT uploader_id_prefix CHECK startsWith(uploader_id, 'ent_'),
    CONSTRAINT upload_id_prefix   CHECK startsWith(upload_id, 'upl_'),
    CONSTRAINT name_format        CHECK length(name) <= 128 AND match(name, '^[a-z0-9_]+(\\.[a-z0-9_]+)*$'),
    CONSTRAINT device_id_format   CHECK match(device_id, '^[a-z0-9][a-z0-9._-]{0,63}$'),
    CONSTRAINT ts_floor           CHECK ts >= toDateTime64('2000-01-01 00:00:00', 6, 'UTC'),
    CONSTRAINT value_finite       CHECK isFinite(value)
)
ENGINE = ReplacingMergeTree(ingested_at)
PARTITION BY toYYYYMM(ts)
ORDER BY (org_id, vehicle_id, name, ts);

-- +goose Down
DROP TABLE signal;
