-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE ingest_activity (
    org_id     LowCardinality(String),
    vehicle_id LowCardinality(String),
    device_id  LowCardinality(String),
    transport  LowCardinality(String),
    minute     DateTime('UTC'),
    messages   SimpleAggregateFunction(sum, UInt64),
    flagged    SimpleAggregateFunction(sum, UInt64),
    refused    SimpleAggregateFunction(sum, UInt64),
    accepted   SimpleAggregateFunction(sum, UInt64),
    rejected   SimpleAggregateFunction(sum, UInt64),
    bytes      SimpleAggregateFunction(sum, UInt64),
    last_at    SimpleAggregateFunction(max, DateTime64(3, 'UTC')),

    CONSTRAINT org_id_prefix     CHECK startsWith(org_id, 'org_'),
    CONSTRAINT vehicle_id_prefix CHECK startsWith(vehicle_id, 'veh_'),
    CONSTRAINT device_id_prefix  CHECK startsWith(device_id, 'ent_'),
    CONSTRAINT transport_known   CHECK transport IN ('http', 'mqtt', 'kafka')
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(minute)
ORDER BY (org_id, minute, vehicle_id, device_id, transport)
TTL minute + INTERVAL 90 DAY;

CREATE TABLE ingest_problem (
    org_id     LowCardinality(String),
    vehicle_id LowCardinality(String),
    device_id  LowCardinality(String),
    key_id     String CODEC(ZSTD(1)),
    transport  LowCardinality(String),
    at         DateTime64(6, 'UTC') CODEC(DoubleDelta, ZSTD(1)),
    kind       LowCardinality(String),
    message    String CODEC(ZSTD(1)),
    upload_id  String CODEC(ZSTD(1)),
    accepted   UInt32,
    rejected   UInt32,
    errors     String CODEC(ZSTD(1)),

    CONSTRAINT org_id_prefix     CHECK startsWith(org_id, 'org_'),
    CONSTRAINT vehicle_id_prefix CHECK startsWith(vehicle_id, 'veh_'),
    CONSTRAINT device_id_prefix  CHECK startsWith(device_id, 'ent_'),
    CONSTRAINT key_id_prefix     CHECK startsWith(key_id, 'mpk_'),
    CONSTRAINT transport_known   CHECK transport IN ('http', 'mqtt', 'kafka'),
    CONSTRAINT kind_known        CHECK kind IN ('invalid_signals', 'malformed', 'too_large', 'rate_limited', 'credential', 'unavailable')
)
ENGINE = MergeTree
PARTITION BY toYYYYMMDD(at)
ORDER BY (org_id, at)
TTL toDateTime(at) + INTERVAL 7 DAY;

-- +goose Down
DROP TABLE ingest_problem;
DROP TABLE ingest_activity;
