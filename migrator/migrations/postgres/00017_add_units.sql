-- +goose Up
ALTER TABLE core.organizations ADD COLUMN units text NOT NULL DEFAULT 'metric';
ALTER TABLE core.organizations ADD CONSTRAINT organizations_units_valid CHECK (units IN ('metric', 'imperial'));
-- A user's own choice, overriding the units of every organization they view.
ALTER TABLE core.users ADD COLUMN units text;
ALTER TABLE core.users ADD CONSTRAINT users_units_valid CHECK (units IS NULL OR units IN ('metric', 'imperial'));

-- +goose Down
ALTER TABLE core.users DROP CONSTRAINT users_units_valid;
ALTER TABLE core.users DROP COLUMN units;
ALTER TABLE core.organizations DROP CONSTRAINT organizations_units_valid;
ALTER TABLE core.organizations DROP COLUMN units;
