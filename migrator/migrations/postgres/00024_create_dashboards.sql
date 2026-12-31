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
    CONSTRAINT dashboards_archived_by_requires_archived_at CHECK (archived_by IS NULL OR archived_at IS NOT NULL),
    UNIQUE (id, org_id)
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

-- Editors only matter while the dashboard is restricted. They reference the
-- membership, so leaving the organization removes them.
CREATE TABLE core.dashboard_editors (
    dashboard_id text        NOT NULL,
    org_id       text        NOT NULL,
    entity_id    text        NOT NULL,
    added_by     text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    added_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (dashboard_id, entity_id),
    FOREIGN KEY (dashboard_id, org_id) REFERENCES core.dashboards (id, org_id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, entity_id) REFERENCES core.memberships (org_id, entity_id) ON DELETE CASCADE
);

CREATE INDEX dashboard_editors_org_id_entity_id_idx ON core.dashboard_editors (org_id, entity_id);

-- Every member could edit dashboards before these permissions existed.
INSERT INTO core.role_permissions (role_id, permission)
SELECT id, 'dashboards.create' FROM core.roles WHERE NOT system
ON CONFLICT DO NOTHING;

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, 'dashboards.manage' FROM core.role_permissions WHERE permission = 'org.update'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM core.role_permissions WHERE permission IN ('dashboards.create', 'dashboards.manage');
DROP TABLE core.dashboard_editors;
DROP TABLE core.dashboard_versions;
DROP TABLE core.dashboards;
