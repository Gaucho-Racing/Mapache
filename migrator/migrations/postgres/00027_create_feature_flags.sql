-- +goose Up
-- Feature flags from the catalog in pkg/flag, whose keys the services
-- validate. A flag is on for someone when it is on for everyone, when their
-- email is a target, or when they are viewing an organization that is one.
CREATE TABLE core.feature_flags (
    key        text        PRIMARY KEY CHECK (key ~ '^[a-z0-9_]+(\.[a-z0-9_]+)+$'),
    everyone   boolean     NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE core.feature_flag_targets (
    flag_key text        NOT NULL REFERENCES core.feature_flags (key) ON DELETE CASCADE,
    email    citext      CHECK (email LIKE '%@%'),
    org_id   text        REFERENCES core.organizations (id) ON DELETE CASCADE,
    added_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT feature_flag_targets_one_target CHECK ((email IS NULL) <> (org_id IS NULL))
);

CREATE UNIQUE INDEX feature_flag_targets_email_idx ON core.feature_flag_targets (flag_key, email) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX feature_flag_targets_org_idx ON core.feature_flag_targets (flag_key, org_id) WHERE org_id IS NOT NULL;
CREATE INDEX feature_flag_targets_by_email_idx ON core.feature_flag_targets (email) WHERE email IS NOT NULL;
CREATE INDEX feature_flag_targets_by_org_idx ON core.feature_flag_targets (org_id) WHERE org_id IS NOT NULL;

-- +goose Down
DROP TABLE core.feature_flag_targets;
DROP TABLE core.feature_flags;
