-- +goose Up
-- Mapache Wingest forwards game telemetry from a Windows PC and, like a phone,
-- identifies the machine so it registers once per organization.
ALTER TABLE core.devices DROP CONSTRAINT devices_kind_check;
ALTER TABLE core.devices ADD CONSTRAINT devices_kind_check
    CHECK (kind IN ('mobile', 'tcm', 'custom', 'wingest'));
ALTER TABLE core.devices DROP CONSTRAINT devices_hardware_id_mobile_only;
ALTER TABLE core.devices ADD CONSTRAINT devices_hardware_id_kinds
    CHECK (hardware_id IS NULL OR kind IN ('mobile', 'wingest'));

-- +goose Down
DELETE FROM auth.entities WHERE id IN (SELECT entity_id FROM core.devices WHERE kind = 'wingest');
ALTER TABLE core.devices DROP CONSTRAINT devices_hardware_id_kinds;
ALTER TABLE core.devices ADD CONSTRAINT devices_hardware_id_mobile_only
    CHECK (hardware_id IS NULL OR kind = 'mobile');
ALTER TABLE core.devices DROP CONSTRAINT devices_kind_check;
ALTER TABLE core.devices ADD CONSTRAINT devices_kind_check
    CHECK (kind IN ('mobile', 'tcm', 'custom'));
