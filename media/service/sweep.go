package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gaucho-racing/mapache/media/config"
	"github.com/gaucho-racing/mapache/media/database"
	"github.com/gaucho-racing/mapache/media/storage"
)

const sweepBatch = 100

// SweepVideos ends videos whose device stopped touching them without
// finishing, so they stop reading as recording forever. Every statement
// rechecks the idle condition, so replicas can sweep at the same time.
func SweepVideos(ctx context.Context, store *storage.Store) {
	ticker := time.NewTicker(config.VideoSweepInterval)
	defer ticker.Stop()
	for {
		cutoff := time.Now().Add(-config.VideoIdleTimeout)
		if n, err := endIdleVideos(cutoff); err != nil {
			slog.Error("end idle videos", "error", err)
		} else if n > 0 {
			slog.Info("ended idle videos", "count", n)
		}
		if n, err := deleteEmptyVideos(ctx, store, cutoff); err != nil {
			slog.Error("delete empty idle videos", "error", err)
		} else if n > 0 {
			slog.Info("deleted empty idle videos", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func endIdleVideos(cutoff time.Time) (int64, error) {
	res := database.DB.Exec(`
		UPDATE media.videos v
		SET ended_at = GREATEST(v.started_at, COALESCE((
				SELECT max(s.started_at + s.duration_us * interval '1 microsecond')
				FROM media.video_segments s
				WHERE s.video_id = v.id AND s.uploaded_at IS NOT NULL), v.started_at)),
			timed_out_at = now(),
			updated_at = now()
		WHERE v.ended_at IS NULL AND v.updated_at < ?
			AND (v.init_uploaded_at IS NOT NULL OR EXISTS (
				SELECT 1 FROM media.video_segments s WHERE s.video_id = v.id AND s.uploaded_at IS NOT NULL))`,
		cutoff)
	return res.RowsAffected, res.Error
}

// deleteEmptyVideos removes idle videos nothing was ever uploaded for, along
// with any object a device put without completing it.
func deleteEmptyVideos(ctx context.Context, store *storage.Store, cutoff time.Time) (int, error) {
	type empty struct{ ID, OrgID, VehicleID string }
	var deleted []empty
	err := database.DB.Raw(`
		DELETE FROM media.videos v
		WHERE v.id IN (
			SELECT id FROM media.videos
			WHERE ended_at IS NULL AND init_uploaded_at IS NULL AND updated_at < ?
			LIMIT ?)
			AND v.ended_at IS NULL AND v.init_uploaded_at IS NULL AND v.updated_at < ?
			AND NOT EXISTS (SELECT 1 FROM media.video_segments s WHERE s.video_id = v.id AND s.uploaded_at IS NOT NULL)
		RETURNING v.id, v.org_id, v.vehicle_id`,
		cutoff, sweepBatch, cutoff).Scan(&deleted).Error
	if err != nil {
		return 0, err
	}
	for _, v := range deleted {
		prefix := fmt.Sprintf("orgs/%s/vehicles/%s/videos/%s/", v.OrgID, v.VehicleID, v.ID)
		if err := store.DeletePrefix(ctx, prefix); err != nil {
			slog.Warn("delete objects of an empty video", "video_id", v.ID, "error", err)
		}
	}
	return len(deleted), nil
}
