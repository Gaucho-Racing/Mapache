-- +goose Up
CREATE SCHEMA admin;

-- Who may sign in to admin, besides ADMIN_BOOTSTRAP_EMAILS. Admins sign in
-- with Google, so they are matched on email rather than a Mapache entity.
CREATE TABLE admin.admins (
    email      citext      PRIMARY KEY CHECK (email LIKE '_%@_%'),
    added_by   citext      NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin.audit_events (
    id         text        PRIMARY KEY CHECK (id LIKE 'aud\_%'),
    actor      citext      NOT NULL,
    action     text        NOT NULL CHECK (action <> ''),
    target     text        NOT NULL DEFAULT '',
    ip         text        NOT NULL,
    user_agent text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_events_created_at_idx ON admin.audit_events (created_at DESC);

-- +goose Down
DROP TABLE admin.audit_events;
DROP TABLE admin.admins;
DROP SCHEMA admin;
