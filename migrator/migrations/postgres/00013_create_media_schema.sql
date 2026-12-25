-- +goose Up
CREATE SCHEMA media;

-- A video recorded by a device for one vehicle. The device uploads an init
-- segment and then numbered segments straight to object storage; rows here
-- only describe them. Times are the device's clock, the same clock its
-- signals use, so video lines up with them.
CREATE TABLE media.videos (
    id               text        PRIMARY KEY CHECK (id LIKE 'vid\_%'),
    org_id           text        NOT NULL,
    vehicle_id       text        NOT NULL,
    device_id        text        NOT NULL,
    codec            text        NOT NULL CHECK (codec IN ('h264', 'hevc')),
    width            integer     NOT NULL CHECK (width BETWEEN 1 AND 8192),
    height           integer     NOT NULL CHECK (height BETWEEN 1 AND 8192),
    started_at       timestamptz NOT NULL CHECK (started_at >= '2000-01-01'),
    ended_at         timestamptz,
    init_size        bigint      CHECK (init_size > 0),
    init_uploaded_at timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, vehicle_id) REFERENCES core.vehicles (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, device_id) REFERENCES core.devices (org_id, entity_id) ON DELETE CASCADE,
    CONSTRAINT videos_ended_after_started CHECK (ended_at IS NULL OR ended_at >= started_at),
    CONSTRAINT videos_init_uploaded_requires_size CHECK (init_uploaded_at IS NULL OR init_size IS NOT NULL)
);

CREATE INDEX videos_vehicle_started_at_idx ON media.videos (org_id, vehicle_id, started_at DESC);

-- A segment row exists once the device asks to upload it; uploaded_at is set
-- after storage confirms the object arrived with the declared size.
CREATE TABLE media.video_segments (
    video_id    text        NOT NULL REFERENCES media.videos (id) ON DELETE CASCADE,
    seq         integer     NOT NULL CHECK (seq >= 0),
    started_at  timestamptz NOT NULL CHECK (started_at >= '2000-01-01'),
    duration_us bigint      NOT NULL CHECK (duration_us BETWEEN 1 AND 60000000),
    size_bytes  bigint      NOT NULL CHECK (size_bytes > 0),
    uploaded_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, seq)
);

-- +goose Down
DROP TABLE media.video_segments;
DROP TABLE media.videos;
DROP SCHEMA media;
