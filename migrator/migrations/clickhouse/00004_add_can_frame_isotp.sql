-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE can_frame ADD COLUMN isotp Bool DEFAULT false AFTER data;
ALTER TABLE can_frame DROP CONSTRAINT data_length;
ALTER TABLE can_frame ADD CONSTRAINT data_length
    CHECK if(isotp, length(data) BETWEEN 1 AND 4095, length(data) <= 8 OR length(data) IN (12, 16, 20, 24, 32, 48, 64));

-- +goose Down
ALTER TABLE can_frame DELETE WHERE isotp SETTINGS mutations_sync = 1;
ALTER TABLE can_frame DROP CONSTRAINT data_length;
ALTER TABLE can_frame ADD CONSTRAINT data_length
    CHECK length(data) <= 8 OR length(data) IN (12, 16, 20, 24, 32, 48, 64);
ALTER TABLE can_frame DROP COLUMN isotp;
