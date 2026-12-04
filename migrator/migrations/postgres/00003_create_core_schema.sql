-- +goose Up
CREATE SCHEMA core;

CREATE TABLE core.users (
    entity_id  text        PRIMARY KEY REFERENCES auth.entities (id) ON DELETE CASCADE,
    first_name text        NOT NULL CHECK (length(btrim(first_name)) BETWEEN 1 AND 100),
    last_name  text        NOT NULL CHECK (length(btrim(last_name)) BETWEEN 1 AND 100),
    avatar_url text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE core.organizations (
    id         text        PRIMARY KEY CHECK (id LIKE 'org\_%'),
    slug       citext      NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) BETWEEN 3 AND 40),
    name       text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    logo_url   text,
    created_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE core.roles (
    id          text        PRIMARY KEY CHECK (id LIKE 'rol\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    name        citext      NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 50),
    description text        NOT NULL DEFAULT '',
    system      boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_org_id_name_key UNIQUE (org_id, name),
    CONSTRAINT roles_org_id_id_key UNIQUE (org_id, id)
);

CREATE UNIQUE INDEX roles_one_system_role_per_org_idx ON core.roles (org_id) WHERE system;

CREATE TABLE core.role_permissions (
    role_id    text NOT NULL REFERENCES core.roles (id) ON DELETE CASCADE,
    permission text NOT NULL,
    PRIMARY KEY (role_id, permission)
);

CREATE TABLE core.memberships (
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    entity_id   text        NOT NULL,
    entity_type text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, entity_id),
    FOREIGN KEY (entity_id, entity_type) REFERENCES auth.entities (id, type) ON DELETE CASCADE
);

CREATE INDEX memberships_entity_id_idx ON core.memberships (entity_id);
CREATE UNIQUE INDEX memberships_service_account_single_org_idx ON core.memberships (entity_id)
    WHERE entity_type = 'service_account';

CREATE TABLE core.membership_roles (
    org_id     text        NOT NULL,
    entity_id  text        NOT NULL,
    role_id    text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, entity_id, role_id),
    FOREIGN KEY (org_id, entity_id) REFERENCES core.memberships (org_id, entity_id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, role_id) REFERENCES core.roles (org_id, id) ON DELETE CASCADE
);

CREATE INDEX membership_roles_org_id_role_id_idx ON core.membership_roles (org_id, role_id);

CREATE TABLE core.invites (
    id          text        PRIMARY KEY CHECK (id LIKE 'inv\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    email       citext      NOT NULL,
    token_hash  bytea       NOT NULL UNIQUE,
    invited_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    expires_at  timestamptz NOT NULL,
    accepted_at timestamptz,
    accepted_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT invites_org_id_id_key UNIQUE (org_id, id),
    CONSTRAINT invites_accepted_by_requires_accepted_at CHECK (accepted_by IS NULL OR accepted_at IS NOT NULL),
    CONSTRAINT invites_accepted_or_revoked CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX invites_org_id_idx ON core.invites (org_id);
CREATE UNIQUE INDEX invites_pending_org_email_idx ON core.invites (org_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE TABLE core.invite_roles (
    org_id    text NOT NULL,
    invite_id text NOT NULL,
    role_id   text NOT NULL,
    PRIMARY KEY (invite_id, role_id),
    FOREIGN KEY (org_id, invite_id) REFERENCES core.invites (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, role_id) REFERENCES core.roles (org_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP SCHEMA core CASCADE;
