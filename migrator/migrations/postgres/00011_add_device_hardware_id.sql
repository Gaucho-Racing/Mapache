-- +goose Up
-- Identifies the physical phone behind a mobile device, so one phone can only
-- be registered once per organization.
ALTER TABLE core.devices ADD COLUMN hardware_id text;
ALTER TABLE core.devices ADD CONSTRAINT devices_hardware_id_length
    CHECK (hardware_id IS NULL OR length(btrim(hardware_id)) BETWEEN 1 AND 200);
ALTER TABLE core.devices ADD CONSTRAINT devices_hardware_id_mobile_only
    CHECK (hardware_id IS NULL OR kind = 'mobile');
CREATE UNIQUE INDEX devices_org_id_hardware_id_idx ON core.devices (org_id, hardware_id)
    WHERE hardware_id IS NOT NULL;

-- +goose Down
DROP INDEX core.devices_org_id_hardware_id_idx;
ALTER TABLE core.devices DROP CONSTRAINT devices_hardware_id_mobile_only;
ALTER TABLE core.devices DROP CONSTRAINT devices_hardware_id_length;
ALTER TABLE core.devices DROP COLUMN hardware_id;
