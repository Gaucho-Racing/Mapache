-- +goose Up
CREATE SCHEMA core;

CREATE TABLE core.users (
    entity_id   text        PRIMARY KEY,
    entity_type text        NOT NULL DEFAULT 'user' CHECK (entity_type = 'user'),
    first_name  text        NOT NULL CHECK (length(btrim(first_name)) BETWEEN 1 AND 100),
    last_name   text        NOT NULL CHECK (length(btrim(last_name)) BETWEEN 1 AND 100),
    avatar_url  text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (entity_id, entity_type) REFERENCES auth.entities (id, type) ON DELETE CASCADE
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

CREATE TABLE core.memberships (
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    entity_id   text        NOT NULL,
    entity_type text        NOT NULL CHECK (entity_type IN ('user', 'service_account')),
    role        text        NOT NULL CHECK (role IN ('owner', 'admin', 'member', 'viewer')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, entity_id),
    FOREIGN KEY (entity_id, entity_type) REFERENCES auth.entities (id, type) ON DELETE CASCADE,
    CONSTRAINT memberships_owner_is_user CHECK (role <> 'owner' OR entity_type = 'user')
);

CREATE INDEX memberships_entity_id_idx ON core.memberships (entity_id);
CREATE UNIQUE INDEX memberships_service_account_single_org_idx ON core.memberships (entity_id)
    WHERE entity_type = 'service_account';

CREATE TABLE core.invites (
    id          text        PRIMARY KEY CHECK (id LIKE 'inv\_%'),
    org_id      text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    email       citext      NOT NULL,
    role        text        NOT NULL CHECK (role IN ('admin', 'member', 'viewer')),
    token_hash  bytea       NOT NULL UNIQUE,
    invited_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    expires_at  timestamptz NOT NULL,
    accepted_at timestamptz,
    accepted_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT invites_accepted_by_requires_accepted_at CHECK (accepted_by IS NULL OR accepted_at IS NOT NULL),
    CONSTRAINT invites_accepted_or_revoked CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX invites_org_id_idx ON core.invites (org_id);
CREATE UNIQUE INDEX invites_pending_org_email_idx ON core.invites (org_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- +goose Down
DROP SCHEMA core CASCADE;
