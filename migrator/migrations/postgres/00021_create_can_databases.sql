-- +goose Up
CREATE TABLE core.can_databases (
    id          text        PRIMARY KEY CHECK (id LIKE 'cdb\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    name        citext      NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    description text        NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    created_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    updated_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, name),
    UNIQUE (org_id, id)
);

-- Versions are immutable: a new DBC file is always a new version. The file is
-- kept byte for byte and parsed on read.
CREATE TABLE core.can_database_versions (
    id            text        PRIMARY KEY CHECK (id LIKE 'cdv\_%'),
    org_id        text        NOT NULL,
    database_id   text        NOT NULL,
    number        integer     NOT NULL CHECK (number > 0),
    note          text        NOT NULL DEFAULT '' CHECK (length(note) <= 500),
    filename      text        NOT NULL CHECK (length(filename) BETWEEN 1 AND 255),
    source        bytea       NOT NULL,
    sha256        bytea       NOT NULL CHECK (length(sha256) = 32),
    node_count    integer     NOT NULL CHECK (node_count >= 0),
    message_count integer     NOT NULL CHECK (message_count >= 0),
    signal_count  integer     NOT NULL CHECK (signal_count >= 0),
    warning_count integer     NOT NULL CHECK (warning_count >= 0),
    created_by    text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (database_id, number),
    UNIQUE (org_id, id),
    FOREIGN KEY (org_id, database_id) REFERENCES core.can_databases (org_id, id) ON DELETE CASCADE
);

-- A vehicle decodes with the version whose effective_from is the latest at or
-- before a frame's time. Versions in use cannot be deleted.
CREATE TABLE core.vehicle_can_databases (
    id             text        PRIMARY KEY CHECK (id LIKE 'vcd\_%'),
    org_id         text        NOT NULL,
    vehicle_id     text        NOT NULL REFERENCES core.vehicles (id) ON DELETE CASCADE,
    version_id     text        NOT NULL,
    effective_from timestamptz NOT NULL,
    created_by     text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (vehicle_id, effective_from),
    FOREIGN KEY (org_id, version_id) REFERENCES core.can_database_versions (org_id, id) ON DELETE RESTRICT
);

CREATE INDEX vehicle_can_databases_version ON core.vehicle_can_databases (version_id);

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, 'can.manage' FROM core.role_permissions WHERE permission = 'vehicles.manage'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM core.role_permissions WHERE permission = 'can.manage';
DROP TABLE core.vehicle_can_databases;
DROP TABLE core.can_database_versions;
DROP TABLE core.can_databases;
