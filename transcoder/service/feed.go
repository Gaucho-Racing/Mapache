package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gaucho-racing/mapache/pkg/jobs"
	"gorm.io/gorm"
)

// Feed queues uploaded segments for transcoding until ctx is done, newest
// first, keeping at most maxQueued waiting so fresh footage never sits behind
// a backfill. A segment whose job was lost is queued again after
// requeueAfter.
func (d Deps) Feed(ctx context.Context, every time.Duration, maxQueued int, requeueAfter time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := d.feed(ctx, maxQueued, requeueAfter); err != nil && ctx.Err() == nil {
			slog.Warn("could not queue segments for transcoding", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

type pendingSegment struct {
	VideoID string
	Seq     int
}

func (d Deps) feed(ctx context.Context, maxQueued int, requeueAfter time.Duration) error {
	stale := time.Now().Add(-requeueAfter)
	return d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var queued int64
		err := tx.Raw(`
			SELECT count(*) FROM media.video_segments
			WHERE uploaded_at IS NOT NULL AND transcoded_at IS NULL AND transcode_error IS NULL
				AND transcode_enqueued_at > ?`, stale).Scan(&queued).Error
		if err != nil {
			return fmt.Errorf("count queued segments: %w", err)
		}
		room := maxQueued - int(queued)
		if room <= 0 {
			return nil
		}
		var due []pendingSegment
		err = tx.Raw(`
			SELECT s.video_id, s.seq FROM media.video_segments s
			JOIN media.videos v ON v.id = s.video_id
			WHERE s.uploaded_at IS NOT NULL AND s.transcoded_at IS NULL AND s.transcode_error IS NULL
				AND v.init_uploaded_at IS NOT NULL
				AND (s.transcode_enqueued_at IS NULL OR s.transcode_enqueued_at <= ?)
			ORDER BY s.uploaded_at DESC
			LIMIT ?
			FOR UPDATE OF s SKIP LOCKED`, stale, room).Scan(&due).Error
		if err != nil {
			return fmt.Errorf("find segments to queue: %w", err)
		}
		for _, s := range due {
			payload := jobs.TranscodeSegmentPayload{VideoID: s.VideoID, Seq: s.Seq}
			if _, err := d.Jobs.Enqueue(ctx, jobs.TranscodeSegment, fmt.Sprintf("%s/%d", s.VideoID, s.Seq), payload); err != nil {
				return err
			}
			err := tx.Exec(`UPDATE media.video_segments SET transcode_enqueued_at = now() WHERE video_id = ? AND seq = ?`,
				s.VideoID, s.Seq).Error
			if err != nil {
				return fmt.Errorf("mark segment queued: %w", err)
			}
		}
		if len(due) > 0 {
			slog.Info("queued segments for transcoding", "count", len(due))
		}
		return nil
	})
}
