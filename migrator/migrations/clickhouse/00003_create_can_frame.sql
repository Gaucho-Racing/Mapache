-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE can_frame (
    org_id      LowCardinality(String),
    vehicle_id  LowCardinality(String),
    ts          DateTime64(6, 'UTC') CODEC(DoubleDelta, ZSTD(1)),
    bus         UInt8,
    can_id      UInt32,
    extended    Bool,
    data        String CODEC(ZSTD(1)),
    device_id   LowCardinality(String),
    uploader_id LowCardinality(String),
    upload_id   String CODEC(ZSTD(1)),
    ingested_at DateTime64(6, 'UTC') DEFAULT now64(6) CODEC(DoubleDelta, ZSTD(1)),

    CONSTRAINT org_id_prefix      CHECK startsWith(org_id, 'org_'),
    CONSTRAINT vehicle_id_prefix  CHECK startsWith(vehicle_id, 'veh_'),
    CONSTRAINT uploader_id_prefix CHECK startsWith(uploader_id, 'ent_'),
    CONSTRAINT upload_id_prefix   CHECK startsWith(upload_id, 'upl_'),
    CONSTRAINT device_id_prefix   CHECK device_id = '' OR startsWith(device_id, 'ent_'),
    CONSTRAINT ts_floor           CHECK ts >= toDateTime64('2000-01-01 00:00:00', 6, 'UTC'),
    CONSTRAINT can_id_range       CHECK can_id <= if(extended, 536870911, 2047),
    CONSTRAINT data_length        CHECK length(data) <= 8 OR length(data) IN (12, 16, 20, 24, 32, 48, 64)
)
ENGINE = ReplacingMergeTree(ingested_at)
PARTITION BY toYYYYMM(ts)
ORDER BY (org_id, vehicle_id, ts, bus, extended, can_id);

ALTER TABLE ingest_problem DROP CONSTRAINT kind_known;
ALTER TABLE ingest_problem ADD CONSTRAINT kind_known
    CHECK kind IN ('invalid_signals', 'invalid_frames', 'malformed', 'too_large', 'rate_limited', 'credential', 'unavailable');

-- +goose Down
ALTER TABLE ingest_problem DROP CONSTRAINT kind_known;
ALTER TABLE ingest_problem ADD CONSTRAINT kind_known
    CHECK kind IN ('invalid_signals', 'malformed', 'too_large', 'rate_limited', 'credential', 'unavailable');
DROP TABLE can_frame;
