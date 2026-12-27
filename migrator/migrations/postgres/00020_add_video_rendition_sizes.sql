-- +goose Up
ALTER TABLE media.video_renditions
    ADD COLUMN init_size bigint CHECK (init_size > 0);

CREATE TABLE media.video_rendition_segments (
    video_id    text        NOT NULL,
    name        text        NOT NULL,
    seq         integer     NOT NULL,
    size_bytes  bigint      NOT NULL CHECK (size_bytes > 0),
    uploaded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, name, seq),
    FOREIGN KEY (video_id, name) REFERENCES media.video_renditions (video_id, name) ON DELETE CASCADE,
    FOREIGN KEY (video_id, seq) REFERENCES media.video_segments (video_id, seq) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE media.video_rendition_segments;
ALTER TABLE media.video_renditions DROP COLUMN init_size;
