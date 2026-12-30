-- +goose Up
-- A bus is one CAN network on a vehicle. Frames name it by number, so the
-- number never changes once frames may have used it; the name can.
CREATE TABLE core.vehicle_can_buses (
    id         text        PRIMARY KEY CHECK (id LIKE 'cbs\_%'),
    org_id     text        NOT NULL,
    vehicle_id text        NOT NULL REFERENCES core.vehicles (id) ON DELETE CASCADE,
    number     smallint    NOT NULL CHECK (number BETWEEN 0 AND 255),
    name       citext      NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 50),
    created_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (vehicle_id, number),
    UNIQUE (vehicle_id, name),
    UNIQUE (vehicle_id, id)
);

INSERT INTO core.vehicle_can_buses (id, org_id, vehicle_id, number, name)
SELECT 'cbs_0' || (
    SELECT string_agg(substr('0123456789abcdefghjkmnpqrstvwxyz', 1 + floor(random() * 32)::int, 1), '')
    FROM generate_series(1, 25) WHERE v.vehicle_id IS NOT NULL
), org_id, vehicle_id, 0, 'Primary'
FROM (SELECT DISTINCT org_id, vehicle_id FROM core.vehicle_can_databases) v;

ALTER TABLE core.vehicle_can_databases ADD COLUMN bus_id text;
UPDATE core.vehicle_can_databases a SET bus_id = b.id
FROM core.vehicle_can_buses b WHERE b.vehicle_id = a.vehicle_id;
ALTER TABLE core.vehicle_can_databases
    ALTER COLUMN bus_id SET NOT NULL,
    DROP CONSTRAINT vehicle_can_databases_vehicle_id_effective_from_key,
    ADD UNIQUE (bus_id, effective_from),
    ADD FOREIGN KEY (vehicle_id, bus_id) REFERENCES core.vehicle_can_buses (vehicle_id, id) ON DELETE CASCADE;

-- +goose Down
DELETE FROM core.vehicle_can_databases a USING core.vehicle_can_buses b
WHERE b.id = a.bus_id AND b.number <> 0;
ALTER TABLE core.vehicle_can_databases
    DROP COLUMN bus_id,
    ADD UNIQUE (vehicle_id, effective_from);
DROP TABLE core.vehicle_can_buses;
