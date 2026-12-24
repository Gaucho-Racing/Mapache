-- +goose Up
-- What Google reports about each admin at sign-in. Access is decided by
-- admin.admins and ADMIN_BOOTSTRAP_EMAILS only, never by a profile.
CREATE TABLE admin.admin_profiles (
    email             citext      PRIMARY KEY CHECK (email LIKE '_%@_%'),
    first_name        text        NOT NULL DEFAULT '',
    last_name         text        NOT NULL DEFAULT '',
    picture_url       text,
    last_signed_in_at timestamptz NOT NULL DEFAULT now(),
    created_at        timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE admin.admin_profiles;
