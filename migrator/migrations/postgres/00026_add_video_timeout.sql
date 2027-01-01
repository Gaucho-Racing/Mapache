-- +goose Up
-- timed_out_at marks a video media ended itself after its device went quiet,
-- at the end of its last uploaded segment. A finish from the device replaces
-- that end and clears it.
ALTER TABLE media.videos
    ADD COLUMN timed_out_at timestamptz,
    ADD CONSTRAINT videos_timed_out_is_ended CHECK (timed_out_at IS NULL OR ended_at IS NOT NULL);

CREATE INDEX videos_recording_updated_at_idx ON media.videos (updated_at) WHERE ended_at IS NULL;

-- +goose Down
DROP INDEX media.videos_recording_updated_at_idx;
ALTER TABLE media.videos DROP COLUMN timed_out_at;
