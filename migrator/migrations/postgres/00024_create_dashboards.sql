-- +goose Up
CREATE TABLE core.dashboards (
    id          text        PRIMARY KEY CHECK (id LIKE 'dsh\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    scope       text        NOT NULL CHECK (scope IN ('personal', 'template')),
    owner_id    text        REFERENCES auth.entities (id) ON DELETE CASCADE,
    title       text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 100),
    forked_from text,
    forked_from_version integer,
    archived_at timestamptz,
    archived_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    updated_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT dashboards_org_id_id_key UNIQUE (org_id, id),
    CONSTRAINT dashboards_personal_has_owner CHECK ((scope = 'personal') = (owner_id IS NOT NULL)),
    CONSTRAINT dashboards_archived_by_requires_archived_at CHECK (archived_by IS NULL OR archived_at IS NOT NULL),
    CONSTRAINT dashboards_fork_names_version CHECK ((forked_from IS NULL) = (forked_from_version IS NULL))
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

ALTER TABLE core.dashboards ADD CONSTRAINT dashboards_forked_from_fkey
    FOREIGN KEY (forked_from, forked_from_version) REFERENCES core.dashboard_versions (dashboard_id, version) ON DELETE SET NULL;

CREATE TABLE core.saved_views (
    id           text        PRIMARY KEY CHECK (id LIKE 'svw\_%'),
    org_id       text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    dashboard_id text,
    owner_id     text        NOT NULL REFERENCES auth.entities (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    state        jsonb       NOT NULL CHECK (jsonb_typeof(state) = 'object'),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, dashboard_id) REFERENCES core.dashboards (org_id, id) ON DELETE CASCADE,
    CONSTRAINT saved_views_owner_name_key UNIQUE NULLS NOT DISTINCT (org_id, owner_id, dashboard_id, name)
);

-- Insert-only: a dashboard version plus view state frozen to absolute values.
CREATE TABLE core.share_links (
    id                text        PRIMARY KEY CHECK (id LIKE 'shl\_%'),
    org_id            text        NOT NULL,
    dashboard_id      text        NOT NULL,
    dashboard_version integer     NOT NULL,
    state             jsonb       NOT NULL CHECK (jsonb_typeof(state) = 'object'),
    created_by        text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, dashboard_id) REFERENCES core.dashboards (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (dashboard_id, dashboard_version) REFERENCES core.dashboard_versions (dashboard_id, version) ON DELETE CASCADE
);

CREATE INDEX share_links_dashboard_id_idx ON core.share_links (dashboard_id);

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, 'templates.manage' FROM core.role_permissions WHERE permission = 'org.update'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM core.role_permissions WHERE permission = 'templates.manage';
DROP TABLE core.share_links;
DROP TABLE core.saved_views;
ALTER TABLE core.dashboards DROP CONSTRAINT dashboards_forked_from_fkey;
DROP TABLE core.dashboard_versions;
DROP TABLE core.dashboards;
