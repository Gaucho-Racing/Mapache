-- +goose Up
-- Per-organization overrides of the defaults in pkg/ratelimit. Limit keys are
-- validated by the services against that catalog, not here.
CREATE TABLE core.org_rate_limits (
    org_id     text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    limit_key  text        NOT NULL CHECK (limit_key ~ '^[a-z0-9_]+(\.[a-z0-9_]+)+$'),
    per_minute bigint      CHECK (per_minute > 0),
    burst      bigint      NOT NULL CHECK (burst > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, limit_key)
);

-- +goose Down
DROP TABLE core.org_rate_limits;
