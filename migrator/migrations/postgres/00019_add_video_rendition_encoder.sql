-- +goose Up
ALTER TABLE media.video_renditions
    ADD COLUMN encoder text CHECK (encoder IN ('x264', 'vaapi'));

UPDATE media.video_renditions r
SET encoder = 'x264'
WHERE EXISTS (
    SELECT 1 FROM media.video_renditions o
    WHERE o.video_id = r.video_id AND o.init_uploaded_at IS NOT NULL
);

ALTER TABLE media.video_renditions
    ADD CONSTRAINT video_renditions_init_has_encoder CHECK (init_uploaded_at IS NULL OR encoder IS NOT NULL);

-- +goose Down
ALTER TABLE media.video_renditions DROP COLUMN encoder;
