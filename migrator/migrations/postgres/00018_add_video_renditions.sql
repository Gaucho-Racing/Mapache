-- +goose Up
-- The transcoder probes a video's footage once and records what it found in
-- source, then fixes the video's renditions so every segment is encoded the
-- same way. source_codecs is the RFC 6381 codecs string players check the
-- original against.
ALTER TABLE media.videos ADD COLUMN source jsonb;
ALTER TABLE media.videos ADD COLUMN source_codecs text;
ALTER TABLE media.videos ADD COLUMN renditions_planned_at timestamptz;

-- A lower quality copy of a video, named by its short side. bitrate is the
-- video's peak and bandwidth what HLS advertises with audio added. Its init
-- segment is written by the first segment encoded, and codecs is read from it.
CREATE TABLE media.video_renditions (
    video_id         text             NOT NULL REFERENCES media.videos (id) ON DELETE CASCADE,
    name             text             NOT NULL CHECK (name ~ '^[0-9]+p$'),
    width            integer          NOT NULL CHECK (width BETWEEN 1 AND 8192),
    height           integer          NOT NULL CHECK (height BETWEEN 1 AND 8192),
    frame_rate       double precision NOT NULL CHECK (frame_rate > 0),
    bitrate          integer          NOT NULL CHECK (bitrate > 0),
    bandwidth        integer          NOT NULL CHECK (bandwidth >= bitrate),
    codecs           text,
    init_uploaded_at timestamptz,
    created_at       timestamptz      NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, name),
    CONSTRAINT video_renditions_init_has_codecs CHECK (init_uploaded_at IS NULL OR codecs IS NOT NULL)
);

-- transcoded_at is set once every rendition of the segment is stored, and
-- transcode_error when it never will be.
ALTER TABLE media.video_segments ADD COLUMN transcode_enqueued_at timestamptz;
ALTER TABLE media.video_segments ADD COLUMN transcoded_at timestamptz;
ALTER TABLE media.video_segments ADD COLUMN transcode_error text;
ALTER TABLE media.video_segments ADD CONSTRAINT video_segments_transcoded_after_upload
    CHECK (transcoded_at IS NULL OR uploaded_at IS NOT NULL);

CREATE INDEX video_segments_untranscoded_idx ON media.video_segments (uploaded_at DESC)
    WHERE uploaded_at IS NOT NULL AND transcoded_at IS NULL AND transcode_error IS NULL;

-- +goose Down
DROP INDEX media.video_segments_untranscoded_idx;
ALTER TABLE media.video_segments DROP CONSTRAINT video_segments_transcoded_after_upload;
ALTER TABLE media.video_segments DROP COLUMN transcode_error;
ALTER TABLE media.video_segments DROP COLUMN transcoded_at;
ALTER TABLE media.video_segments DROP COLUMN transcode_enqueued_at;
DROP TABLE media.video_renditions;
ALTER TABLE media.videos DROP COLUMN renditions_planned_at;
ALTER TABLE media.videos DROP COLUMN source_codecs;
ALTER TABLE media.videos DROP COLUMN source;
