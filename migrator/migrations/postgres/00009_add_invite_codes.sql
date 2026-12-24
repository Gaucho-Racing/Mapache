-- +goose Up
-- Direct invites are accepted by the account whose verified email they were
-- sent to, so they no longer carry a secret token.
ALTER TABLE core.invites DROP COLUMN token_hash;
ALTER TABLE core.invites ADD COLUMN declined_at timestamptz;
ALTER TABLE core.invites DROP CONSTRAINT invites_accepted_or_revoked;
ALTER TABLE core.invites ADD CONSTRAINT invites_one_outcome
    CHECK (num_nonnulls(accepted_at, revoked_at, declined_at) <= 1);

DROP INDEX core.invites_pending_org_email_idx;
CREATE UNIQUE INDEX invites_pending_org_email_idx ON core.invites (org_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL AND declined_at IS NULL;
CREATE INDEX invites_pending_email_idx ON core.invites (email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL AND declined_at IS NULL;

-- Reusable codes anyone can use to join an organization with the code's
-- roles. Codes are meant to be shared, so they are stored as written.
CREATE TABLE core.invite_codes (
    id         text        PRIMARY KEY CHECK (id LIKE 'icd\_%'),
    org_id     text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    code       text        NOT NULL UNIQUE CHECK (code ~ '^[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}$'),
    created_by text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    expires_at timestamptz,
    max_uses   integer     CHECK (max_uses IS NULL OR max_uses > 0),
    uses       integer     NOT NULL DEFAULT 0 CHECK (uses >= 0),
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT invite_codes_org_id_id_key UNIQUE (org_id, id),
    CONSTRAINT invite_codes_uses_within_max CHECK (max_uses IS NULL OR uses <= max_uses)
);

CREATE INDEX invite_codes_org_id_idx ON core.invite_codes (org_id);

CREATE TABLE core.invite_code_roles (
    org_id  text NOT NULL,
    code_id text NOT NULL,
    role_id text NOT NULL,
    PRIMARY KEY (code_id, role_id),
    FOREIGN KEY (org_id, code_id) REFERENCES core.invite_codes (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, role_id) REFERENCES core.roles (org_id, id) ON DELETE CASCADE
);

CREATE TABLE core.invite_code_redemptions (
    code_id     text        NOT NULL REFERENCES core.invite_codes (id) ON DELETE CASCADE,
    entity_id   text        NOT NULL REFERENCES auth.entities (id) ON DELETE CASCADE,
    redeemed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (code_id, entity_id)
);

-- +goose Down
DROP TABLE core.invite_code_redemptions;
DROP TABLE core.invite_code_roles;
DROP TABLE core.invite_codes;

DROP INDEX core.invites_pending_email_idx;
DROP INDEX core.invites_pending_org_email_idx;
UPDATE core.invites SET revoked_at = declined_at WHERE declined_at IS NOT NULL;
ALTER TABLE core.invites DROP CONSTRAINT invites_one_outcome;
ALTER TABLE core.invites DROP COLUMN declined_at;
ALTER TABLE core.invites ADD CONSTRAINT invites_accepted_or_revoked CHECK (accepted_at IS NULL OR revoked_at IS NULL);
CREATE UNIQUE INDEX invites_pending_org_email_idx ON core.invites (org_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- Old tokens cannot be recovered; these placeholders keep the column unique
-- and never match a presented token.
ALTER TABLE core.invites ADD COLUMN token_hash bytea;
UPDATE core.invites SET token_hash = sha256(convert_to(id, 'UTF8'));
ALTER TABLE core.invites ALTER COLUMN token_hash SET NOT NULL;
ALTER TABLE core.invites ADD CONSTRAINT invites_token_hash_key UNIQUE (token_hash);
