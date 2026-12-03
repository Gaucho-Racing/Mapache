-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

CREATE SCHEMA auth;

CREATE TABLE auth.entities (
    id          text        PRIMARY KEY,
    type        text        NOT NULL CHECK (type IN ('user', 'service_account')),
    disabled_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT entities_id_matches_type CHECK (
        (type = 'user' AND id LIKE 'usr\_%')
        OR (type = 'service_account' AND id LIKE 'sa\_%')
    ),
    CONSTRAINT entities_id_type_key UNIQUE (id, type)
);

CREATE TABLE auth.password_credentials (
    entity_id   text        PRIMARY KEY,
    entity_type text        NOT NULL DEFAULT 'user' CHECK (entity_type = 'user'),
    email       citext      NOT NULL UNIQUE,
    hash        text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (entity_id, entity_type) REFERENCES auth.entities (id, type) ON DELETE CASCADE
);

CREATE TABLE auth.auth_events (
    id         text        PRIMARY KEY,
    entity_id  text        REFERENCES auth.entities (id),
    session_id text,
    event      text        NOT NULL CHECK (event IN ('login_succeeded', 'login_failed', 'refreshed', 'logged_out')),
    method     text        NOT NULL CHECK (method IN ('password')),
    email      citext,
    token_jti  text,
    ip         inet        NOT NULL,
    user_agent text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX auth_events_entity_id_created_at_idx ON auth.auth_events (entity_id, created_at DESC);
CREATE INDEX auth_events_email_created_at_idx ON auth.auth_events (email, created_at DESC);
CREATE INDEX auth_events_session_id_created_at_idx ON auth.auth_events (session_id, created_at DESC);

-- +goose Down
DROP SCHEMA auth CASCADE;
