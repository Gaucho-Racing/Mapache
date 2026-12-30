-- +goose Up
-- One row per organization holds its default rules; a row with a database_id
-- overrides them for that database.
CREATE TABLE core.can_review_rules (
    org_id                  text        NOT NULL REFERENCES core.organizations (id) ON DELETE CASCADE,
    database_id             text,
    required_approvals      smallint    NOT NULL CHECK (required_approvals BETWEEN 0 AND 10),
    dismiss_stale_approvals boolean     NOT NULL,
    require_up_to_date      boolean     NOT NULL,
    updated_by              text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    updated_at              timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (org_id, database_id),
    FOREIGN KEY (org_id, database_id) REFERENCES core.can_databases (org_id, id) ON DELETE CASCADE
);

CREATE TABLE core.can_proposals (
    id          text        PRIMARY KEY CHECK (id LIKE 'cpr\_%'),
    org_id      text        NOT NULL,
    database_id text        NOT NULL,
    number      integer     NOT NULL CHECK (number > 0),
    title       text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
    description text        NOT NULL DEFAULT '' CHECK (length(description) <= 5000),
    status      text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'merged', 'closed')),
    version_id  text,
    created_by  text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    merged_by   text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    merged_at   timestamptz,
    closed_by   text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    closed_at   timestamptz,
    UNIQUE (database_id, number),
    UNIQUE (org_id, id),
    CHECK ((status = 'merged') = (merged_at IS NOT NULL)),
    CHECK ((status = 'closed') = (closed_at IS NOT NULL)),
    FOREIGN KEY (org_id, database_id) REFERENCES core.can_databases (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, version_id) REFERENCES core.can_database_versions (org_id, id) ON DELETE SET NULL (version_id)
);

CREATE INDEX can_proposals_open ON core.can_proposals (database_id) WHERE status = 'open';

-- Each upload to a proposal is a revision, diffed against the version that was
-- latest when it was uploaded.
CREATE TABLE core.can_proposal_revisions (
    id              text        PRIMARY KEY CHECK (id LIKE 'cpv\_%'),
    org_id          text        NOT NULL,
    proposal_id     text        NOT NULL,
    number          integer     NOT NULL CHECK (number > 0),
    base_version_id text,
    filename        text        NOT NULL CHECK (length(filename) BETWEEN 1 AND 255),
    source          bytea       NOT NULL,
    sha256          bytea       NOT NULL CHECK (length(sha256) = 32),
    node_count      integer     NOT NULL CHECK (node_count >= 0),
    message_count   integer     NOT NULL CHECK (message_count >= 0),
    signal_count    integer     NOT NULL CHECK (signal_count >= 0),
    warning_count   integer     NOT NULL CHECK (warning_count >= 0),
    created_by      text        REFERENCES auth.entities (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (proposal_id, number),
    UNIQUE (org_id, id),
    FOREIGN KEY (org_id, proposal_id) REFERENCES core.can_proposals (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, base_version_id) REFERENCES core.can_database_versions (org_id, id) ON DELETE SET NULL (base_version_id)
);

CREATE TABLE core.can_proposal_reviews (
    id          text        PRIMARY KEY CHECK (id LIKE 'crw\_%'),
    org_id      text        NOT NULL,
    proposal_id text        NOT NULL,
    revision_id text        NOT NULL,
    reviewer_id text        NOT NULL REFERENCES auth.entities (id) ON DELETE CASCADE,
    state       text        NOT NULL CHECK (state IN ('approved', 'changes_requested', 'commented')),
    body        text        NOT NULL DEFAULT '' CHECK (length(body) <= 5000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (state <> 'commented' OR length(btrim(body)) > 0),
    FOREIGN KEY (org_id, proposal_id) REFERENCES core.can_proposals (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, revision_id) REFERENCES core.can_proposal_revisions (org_id, id) ON DELETE CASCADE
);

CREATE INDEX can_proposal_reviews_proposal ON core.can_proposal_reviews (proposal_id, created_at);

ALTER TABLE core.can_database_versions
    ADD COLUMN proposal_id text,
    ADD FOREIGN KEY (org_id, proposal_id) REFERENCES core.can_proposals (org_id, id) ON DELETE SET NULL (proposal_id);

INSERT INTO core.role_permissions (role_id, permission)
SELECT role_id, p FROM core.role_permissions, unnest(ARRAY['can.review', 'can.bypass']) AS p
WHERE permission = 'roles.manage'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM core.role_permissions WHERE permission IN ('can.review', 'can.bypass');
ALTER TABLE core.can_database_versions DROP COLUMN proposal_id;
DROP TABLE core.can_proposal_reviews;
DROP TABLE core.can_proposal_revisions;
DROP TABLE core.can_proposals;
DROP TABLE core.can_review_rules;
