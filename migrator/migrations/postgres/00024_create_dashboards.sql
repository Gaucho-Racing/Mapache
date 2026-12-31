-- +goose Up
CREATE TABLE core.dashboards (
    id          text        PRIMARY KEY CHECK (id LIKE 'dsh\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    title       text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 100),
    restricted  boolean     NOT NULL DEFAULT false,
    archived_at timestamptz,
    archived_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    updated_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT dashboards_archived_by_requires_archived_at CHECK (archived_by IS NULL OR archived_at IS NOT NULL)
);

CREATE INDEX dashboards_org_id_idx ON core.dashboards (org_id);

-- Insert-only: the current version is the highest one.
CREATE TABLE core.dashboard_versions (
    dashboard_id text        NOT NULL REFERENCES core.dashboards (id) ON DELETE CASCADE,
    version      integer     NOT NULL CHECK (version > 0),
    doc          jsonb       NOT NULL CHECK (jsonb_typeof(doc) = 'object'),
    doc_schema   integer     NOT NULL CHECK (doc_schema > 0),
    message      text        NOT NULL DEFAULT '' CHECK (length(message) <= 500),
    created_by   text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (dashboard_id, version)
);

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, 'dashboards.manage' FROM core.role_permissions WHERE permission = 'org.update'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM core.role_permissions WHERE permission = 'dashboards.manage';
DROP TABLE core.dashboard_versions;
DROP TABLE core.dashboards;
