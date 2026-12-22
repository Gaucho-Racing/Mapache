-- +goose Up
-- Set while Kafka ingest is on for a connection, so its key has topics.
ALTER TABLE core.device_vehicles ADD COLUMN kafka_enabled_at timestamptz;

-- +goose Down
ALTER TABLE core.device_vehicles DROP COLUMN kafka_enabled_at;
