-- +goose Up
ALTER TABLE auth.entities ADD COLUMN email_verified_at timestamptz;

-- One row per code sent. Only a hash of the code is stored, salted with the
-- row's ID, and a code only verifies the address it was sent to.
CREATE TABLE auth.email_verifications (
    id          text        PRIMARY KEY CHECK (id LIKE 'emv\_%'),
    entity_id   text        NOT NULL REFERENCES auth.entities (id) ON DELETE CASCADE,
    email       citext      NOT NULL,
    code_hash   bytea       NOT NULL,
    attempts    integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX email_verifications_entity_id_created_at_idx ON auth.email_verifications (entity_id, created_at DESC);

-- +goose Down
DROP TABLE auth.email_verifications;
ALTER TABLE auth.entities DROP COLUMN email_verified_at;
