-- +goose Up
ALTER TABLE auth.entities DROP CONSTRAINT entities_type_check;
ALTER TABLE auth.entities ADD CONSTRAINT entities_type_check CHECK (type IN ('user', 'service_account', 'device'));

ALTER TABLE auth.auth_events DROP CONSTRAINT auth_events_method_check;
ALTER TABLE auth.auth_events ADD CONSTRAINT auth_events_method_check CHECK (method IN ('password', 'api_key'));

CREATE TABLE auth.api_keys (
    id           text        PRIMARY KEY CHECK (id LIKE 'mpk\_%'),
    entity_id    text        NOT NULL,
    entity_type  text        NOT NULL CHECK (entity_type IN ('service_account', 'device')),
    token_hash   bytea       NOT NULL,
    expires_at   timestamptz,
    last_used_at timestamptz,
    revoked_at   timestamptz,
    revoked_by   text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_by   text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (entity_id, entity_type) REFERENCES auth.entities (id, type) ON DELETE CASCADE,
    CONSTRAINT api_keys_revoked_by_requires_revoked_at CHECK (revoked_by IS NULL OR revoked_at IS NOT NULL)
);

CREATE INDEX api_keys_entity_id_idx ON auth.api_keys (entity_id);

ALTER TABLE core.vehicles ADD CONSTRAINT vehicles_org_id_id_key UNIQUE (org_id, id);

CREATE TABLE core.devices (
    entity_id   text        PRIMARY KEY,
    entity_type text        NOT NULL DEFAULT 'device' CHECK (entity_type = 'device'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    kind        text        NOT NULL CHECK (kind IN ('mobile', 'tcm', 'custom')),
    name        citext      NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    created_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    updated_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (entity_id, entity_type) REFERENCES auth.entities (id, type) ON DELETE CASCADE,
    CONSTRAINT devices_org_id_name_key UNIQUE (org_id, name),
    CONSTRAINT devices_org_id_entity_id_key UNIQUE (org_id, entity_id)
);

-- One row per vehicle a device uploads for, each with its own key.
CREATE TABLE core.device_vehicles (
    org_id     text        NOT NULL,
    device_id  text        NOT NULL,
    vehicle_id text        NOT NULL,
    api_key_id text        NOT NULL UNIQUE REFERENCES auth.api_keys (id) ON DELETE CASCADE,
    created_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, vehicle_id),
    FOREIGN KEY (org_id, device_id) REFERENCES core.devices (org_id, entity_id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, vehicle_id) REFERENCES core.vehicles (org_id, id) ON DELETE CASCADE
);

CREATE INDEX device_vehicles_vehicle_id_idx ON core.device_vehicles (vehicle_id);

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, 'devices.manage' FROM core.role_permissions WHERE permission = 'vehicles.manage'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM core.role_permissions WHERE permission = 'devices.manage';
DROP TABLE core.device_vehicles;
DROP TABLE core.devices;
ALTER TABLE core.vehicles DROP CONSTRAINT vehicles_org_id_id_key;
DROP TABLE auth.api_keys;

DELETE FROM auth.auth_events WHERE method = 'api_key'
    OR entity_id IN (SELECT id FROM auth.entities WHERE type = 'device');
DELETE FROM auth.entities WHERE type = 'device';

ALTER TABLE auth.auth_events DROP CONSTRAINT auth_events_method_check;
ALTER TABLE auth.auth_events ADD CONSTRAINT auth_events_method_check CHECK (method IN ('password'));

ALTER TABLE auth.entities DROP CONSTRAINT entities_type_check;
ALTER TABLE auth.entities ADD CONSTRAINT entities_type_check CHECK (type IN ('user', 'service_account'));
