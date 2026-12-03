-- +goose Up
CREATE TABLE auth.sessions (
    id             text        PRIMARY KEY CHECK (id LIKE 'ses\_%'),
    entity_id      text        NOT NULL REFERENCES auth.entities (id) ON DELETE CASCADE,
    ip             inet        NOT NULL,
    user_agent     text        NOT NULL DEFAULT '',
    expires_at     timestamptz NOT NULL,
    last_seen_at   timestamptz NOT NULL DEFAULT now(),
    revoked_at     timestamptz,
    revoked_reason text        CHECK (revoked_reason IN ('logout', 'reuse', 'password_change', 'disabled', 'admin')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT sessions_revocation_has_reason CHECK ((revoked_at IS NULL) = (revoked_reason IS NULL))
);

CREATE INDEX sessions_entity_id_idx ON auth.sessions (entity_id);

CREATE TABLE auth.refresh_tokens (
    id         text        PRIMARY KEY CHECK (id LIKE 'mprt\_%'),
    session_id text        NOT NULL REFERENCES auth.sessions (id) ON DELETE CASCADE,
    token_hash bytea       NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_session_id_idx ON auth.refresh_tokens (session_id);

-- +goose Down
DROP TABLE auth.refresh_tokens;
DROP TABLE auth.sessions;
