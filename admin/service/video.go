package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

type Video struct {
	ID             string
	OrgID          string
	OrgName        string
	VehicleID      string
	VehicleName    string
	VehicleSlug    string
	DeviceID       string
	DeviceName     string
	Codec          string
	Width          int
	Height         int
	StartedAt      time.Time
	EndedAt        *time.Time
	InitSize       *int64
	InitUploadedAt *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Segments       int64
	Uploaded       int64
	UploadedBytes  int64
	DurationUS     int64 `gorm:"column:duration_us"`
}

func (v Video) Recording() bool { return v.EndedAt == nil }

func (v Video) Pending() int64 { return v.Segments - v.Uploaded }

// Length is the span the device recorded, or the uploaded footage while it
// is still recording.
func (v Video) Length() time.Duration {
	if v.EndedAt != nil {
		return v.EndedAt.Sub(v.StartedAt).Round(time.Second)
	}
	return (time.Duration(v.DurationUS) * time.Microsecond).Round(time.Second)
}

var VideoStatuses = []string{"recording", "finished", "pending"}

type VideoFilter struct {
	OrgID     string
	VehicleID string
	DeviceID  string
	Status    string
}

const videoSelect = `
	SELECT mv.id, mv.org_id, o.name AS org_name, mv.vehicle_id, v.name AS vehicle_name, v.slug AS vehicle_slug,
		mv.device_id, d.name AS device_name, mv.codec, mv.width, mv.height, mv.started_at, mv.ended_at,
		mv.init_size, mv.init_uploaded_at, mv.created_at, mv.updated_at,
		coalesce(s.segments, 0) AS segments, coalesce(s.uploaded, 0) AS uploaded,
		coalesce(s.uploaded_bytes, 0) AS uploaded_bytes, coalesce(s.duration_us, 0) AS duration_us
	FROM media.videos mv
	JOIN core.organizations o ON o.id = mv.org_id
	JOIN core.vehicles v ON v.id = mv.vehicle_id
	JOIN core.devices d ON d.entity_id = mv.device_id
	LEFT JOIN LATERAL (
		SELECT count(*) AS segments, count(uploaded_at) AS uploaded,
			sum(size_bytes) FILTER (WHERE uploaded_at IS NOT NULL) AS uploaded_bytes,
			sum(duration_us) FILTER (WHERE uploaded_at IS NOT NULL) AS duration_us
		FROM media.video_segments WHERE video_id = mv.id
	) s ON true`

func ListVideos(ctx context.Context, f VideoFilter, page int) ([]Video, bool, error) {
	var rows []Video
	err := database.DB.WithContext(ctx).Raw(videoSelect+`
		WHERE (@org = '' OR mv.org_id = @org)
			AND (@vehicle = '' OR mv.vehicle_id = @vehicle)
			AND (@device = '' OR mv.device_id = @device)
			AND (@status = ''
				OR (@status = 'recording' AND mv.ended_at IS NULL)
				OR (@status = 'finished' AND mv.ended_at IS NOT NULL)
				OR (@status = 'pending' AND (mv.init_uploaded_at IS NULL OR coalesce(s.uploaded, 0) < coalesce(s.segments, 0))))
		ORDER BY mv.started_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("org", f.OrgID), sql.Named("vehicle", f.VehicleID), sql.Named("device", f.DeviceID),
		sql.Named("status", f.Status), sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list videos: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

func GetVideo(ctx context.Context, videoID string) (*Video, error) {
	var rows []Video
	if err := database.DB.WithContext(ctx).Raw(videoSelect+` WHERE mv.id = @id`, sql.Named("id", videoID)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("get video %s: %w", videoID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

type VideoSegment struct {
	Seq        int
	StartedAt  time.Time
	DurationUS int64 `gorm:"column:duration_us"`
	SizeBytes  int64
	UploadedAt *time.Time
	CreatedAt  time.Time
	// GapBefore is how long after the previous segment ended this one starts,
	// which is where the player shows a discontinuity.
	GapBefore time.Duration `gorm:"-"`
}

func (s VideoSegment) Duration() time.Duration {
	return (time.Duration(s.DurationUS) * time.Microsecond).Round(time.Millisecond)
}

func ListVideoSegments(ctx context.Context, videoID string) ([]VideoSegment, error) {
	var rows []VideoSegment
	err := database.DB.WithContext(ctx).Raw(`
		SELECT seq, started_at, duration_us, size_bytes, uploaded_at, created_at
		FROM media.video_segments WHERE video_id = ? ORDER BY seq`, videoID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list segments of %s: %w", videoID, err)
	}
	for i := 1; i < len(rows); i++ {
		prev := rows[i-1]
		end := prev.StartedAt.Add(time.Duration(prev.DurationUS) * time.Microsecond)
		if gap := rows[i].StartedAt.Sub(end); gap > 50*time.Millisecond || rows[i].Seq != prev.Seq+1 {
			rows[i].GapBefore = gap.Round(time.Millisecond)
		}
	}
	return rows, nil
}
