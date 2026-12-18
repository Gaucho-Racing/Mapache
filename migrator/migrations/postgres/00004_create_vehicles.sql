-- +goose Up
CREATE TABLE core.vehicles (
    id          text        PRIMARY KEY CHECK (id LIKE 'veh\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    slug        citext      NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) BETWEEN 2 AND 40),
    name        text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    description text        NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    archived_at timestamptz,
    created_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, slug),
    UNIQUE (org_id, id)
);

ALTER TABLE core.organizations
    ADD COLUMN default_vehicle_id text,
    ADD CONSTRAINT organizations_default_vehicle_fkey FOREIGN KEY (id, default_vehicle_id)
        REFERENCES core.vehicles (org_id, id) ON DELETE SET NULL (default_vehicle_id);

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, 'vehicles.manage' FROM core.role_permissions WHERE permission = 'org.update'
ON CONFLICT DO NOTHING;

-- +goose Down
ALTER TABLE core.organizations DROP COLUMN default_vehicle_id;
DROP TABLE core.vehicles;
DELETE FROM core.role_permissions WHERE permission = 'vehicles.manage';
