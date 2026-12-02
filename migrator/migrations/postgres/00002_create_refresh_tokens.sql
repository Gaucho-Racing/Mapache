-- +goose Up
CREATE TABLE auth.refresh_tokens (
    id         text        PRIMARY KEY CHECK (id LIKE 'rt\_%'),
    entity_id  text        NOT NULL REFERENCES auth.entities (id) ON DELETE CASCADE,
    family_id  text        NOT NULL CHECK (family_id LIKE 'rtf\_%'),
    token_hash bytea       NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_family_id_idx ON auth.refresh_tokens (family_id);
CREATE INDEX refresh_tokens_entity_id_idx ON auth.refresh_tokens (entity_id);

-- +goose Down
DROP TABLE auth.refresh_tokens;
