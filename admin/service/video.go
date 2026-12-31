package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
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
	TimedOutAt     *time.Time
	InitSize       *int64
	InitUploadedAt *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Segments       int64
	Uploaded       int64
	UploadedBytes  int64
	DurationUS     int64 `gorm:"column:duration_us"`

	Source              []byte
	RenditionsPlannedAt *time.Time
	Renditions          int64
	Encoder             *string
	Transcoded          int64
	TranscodeFailed     int64
	SourceCodecs        *string
	PeakBitrate         int64
}

// OriginalBitrateLabel is the original's busiest segment, which is what its
// playlist tells players it needs.
func (v Video) OriginalBitrateLabel() string { return bitrateLabel(v.PeakBitrate) }

// OriginalName labels the original the way renditions are named, by its
// short side.
func (v Video) OriginalName() string {
	w, h := v.Width, v.Height
	if src := v.ParsedSource(); src != nil {
		w, h = src.Width, src.Height
	}
	return strconv.Itoa(min(w, h)) + "p"
}

// OriginalStored is the original as uploaded, init segment included.
func (v Video) OriginalStored() int64 {
	if v.InitSize == nil {
		return v.UploadedBytes
	}
	return v.UploadedBytes + *v.InitSize
}

func (v Video) Recording() bool { return v.EndedAt == nil }

func (v Video) Pending() int64 { return v.Segments - v.Uploaded }

// TranscodeWaiting is uploaded footage the transcoder has not finished or
// given up on.
func (v Video) TranscodeWaiting() int64 { return v.Uploaded - v.Transcoded - v.TranscodeFailed }

func (v Video) EncoderLabel() string { return encoderLabel(v.Encoder) }

func encoderLabel(encoder *string) string {
	switch {
	case encoder == nil:
		return ""
	case *encoder == "vaapi":
		return "GPU (VAAPI)"
	default:
		return *encoder
	}
}

// VideoSource is what the transcoder read from a video's first segment and
// planned its renditions from.
type VideoSource struct {
	Codec         string `json:"codec"`
	PixFmt        string `json:"pix_fmt"`
	Transfer      string `json:"color_transfer"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Rotation      int    `json:"rotation"`
	FrameRate     string `json:"frame_rate"`
	AudioCodec    string `json:"audio_codec"`
	AudioChannels int    `json:"audio_channels"`
}

func (s VideoSource) FPS() string {
	num, den, ok := strings.Cut(s.FrameRate, "/")
	if !ok {
		den = "1"
	}
	n, err1 := strconv.ParseFloat(num, 64)
	d, err2 := strconv.ParseFloat(den, 64)
	if err1 != nil || err2 != nil || d == 0 {
		return s.FrameRate
	}
	return strconv.FormatFloat(n/d, 'f', -1, 64)
}

func (v Video) ParsedSource() *VideoSource {
	if len(v.Source) == 0 {
		return nil
	}
	var src VideoSource
	if json.Unmarshal(v.Source, &src) != nil {
		return nil
	}
	return &src
}

// Length is the span the device recorded, or the uploaded footage while it
// is still recording.
func (v Video) Length() time.Duration {
	if v.EndedAt != nil {
		return v.EndedAt.Sub(v.StartedAt).Round(time.Second)
	}
	return (time.Duration(v.DurationUS) * time.Microsecond).Round(time.Second)
}

var VideoStatuses = []string{"recording", "finished", "timed out", "pending", "transcoding", "transcode failed"}

type VideoFilter struct {
	OrgID     string
	VehicleID string
	DeviceID  string
	Status    string
}

const videoSelect = `
	SELECT mv.id, mv.org_id, o.name AS org_name, mv.vehicle_id, v.name AS vehicle_name, v.slug AS vehicle_slug,
		mv.device_id, d.name AS device_name, mv.codec, mv.width, mv.height, mv.started_at, mv.ended_at, mv.timed_out_at,
		mv.init_size, mv.init_uploaded_at, mv.created_at, mv.updated_at,
		coalesce(s.segments, 0) AS segments, coalesce(s.uploaded, 0) AS uploaded,
		coalesce(s.uploaded_bytes, 0) AS uploaded_bytes, coalesce(s.duration_us, 0) AS duration_us,
		mv.source, mv.renditions_planned_at, coalesce(r.renditions, 0) AS renditions, r.encoder,
		coalesce(s.transcoded, 0) AS transcoded, coalesce(s.transcode_failed, 0) AS transcode_failed,
		mv.source_codecs, coalesce(s.peak_bitrate, 0) AS peak_bitrate
	FROM media.videos mv
	JOIN core.organizations o ON o.id = mv.org_id
	JOIN core.vehicles v ON v.id = mv.vehicle_id
	JOIN core.devices d ON d.entity_id = mv.device_id
	LEFT JOIN LATERAL (
		SELECT count(*) AS segments, count(uploaded_at) AS uploaded,
			sum(size_bytes) FILTER (WHERE uploaded_at IS NOT NULL) AS uploaded_bytes,
			sum(duration_us) FILTER (WHERE uploaded_at IS NOT NULL) AS duration_us,
			count(transcoded_at) AS transcoded, count(transcode_error) AS transcode_failed,
			max(size_bytes * 8000000 / nullif(duration_us, 0)) FILTER (WHERE uploaded_at IS NOT NULL) AS peak_bitrate
		FROM media.video_segments WHERE video_id = mv.id
	) s ON true
	LEFT JOIN LATERAL (
		SELECT count(*) AS renditions, min(encoder) AS encoder
		FROM media.video_renditions WHERE video_id = mv.id
	) r ON true`

func ListVideos(ctx context.Context, f VideoFilter, page int) ([]Video, bool, error) {
	var rows []Video
	err := database.DB.WithContext(ctx).Raw(videoSelect+`
		WHERE (@org = '' OR mv.org_id = @org)
			AND (@vehicle = '' OR mv.vehicle_id = @vehicle)
			AND (@device = '' OR mv.device_id = @device)
			AND (@status = ''
				OR (@status = 'recording' AND mv.ended_at IS NULL)
				OR (@status = 'finished' AND mv.ended_at IS NOT NULL)
				OR (@status = 'timed out' AND mv.timed_out_at IS NOT NULL)
				OR (@status = 'pending' AND (mv.init_uploaded_at IS NULL OR coalesce(s.uploaded, 0) < coalesce(s.segments, 0)))
				OR (@status = 'transcoding' AND coalesce(s.transcoded, 0) + coalesce(s.transcode_failed, 0) < coalesce(s.uploaded, 0))
				OR (@status = 'transcode failed' AND coalesce(s.transcode_failed, 0) > 0))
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

	TranscodeEnqueuedAt *time.Time
	TranscodedAt        *time.Time
	TranscodeError      *string

	// GapBefore is how long after the previous segment ended this one starts,
	// which is where the player shows a discontinuity.
	GapBefore time.Duration `gorm:"-"`
}

func (s VideoSegment) Duration() time.Duration {
	return (time.Duration(s.DurationUS) * time.Microsecond).Round(time.Millisecond)
}

// TranscodeStatus mirrors how the transcoder treats the segment: queued
// segments go back in the queue if they sit there for an hour.
func (s VideoSegment) TranscodeStatus() string {
	switch {
	case s.UploadedAt == nil:
		return ""
	case s.TranscodedAt != nil:
		return "transcoded"
	case s.TranscodeError != nil:
		return "failed"
	case s.TranscodeEnqueuedAt != nil && time.Since(*s.TranscodeEnqueuedAt) < time.Hour:
		return "queued"
	default:
		return "waiting"
	}
}

func ListVideoSegments(ctx context.Context, videoID string) ([]VideoSegment, error) {
	var rows []VideoSegment
	err := database.DB.WithContext(ctx).Raw(`
		SELECT seq, started_at, duration_us, size_bytes, uploaded_at, created_at,
			transcode_enqueued_at, transcoded_at, transcode_error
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

type VideoRendition struct {
	Name           string
	Width          int
	Height         int
	FrameRate      float64
	Bitrate        int64
	Bandwidth      int64
	Codecs         *string
	Encoder        *string
	InitSize       *int64
	InitUploadedAt *time.Time
	CreatedAt      time.Time
	Segments       int64
	SegmentBytes   int64
}

// Stored is every segment of the rendition so far plus its init segment.
func (r VideoRendition) Stored() int64 {
	if r.InitSize == nil {
		return r.SegmentBytes
	}
	return r.SegmentBytes + *r.InitSize
}

func (r VideoRendition) BitrateLabel() string   { return bitrateLabel(r.Bitrate) }
func (r VideoRendition) BandwidthLabel() string { return bitrateLabel(r.Bandwidth) }

func bitrateLabel(bps int64) string {
	if bps >= 1_000_000 {
		return strconv.FormatFloat(float64(bps)/1e6, 'g', 3, 64) + " Mbps"
	}
	return strconv.FormatInt(bps/1000, 10) + " kbps"
}

func (r VideoRendition) EncoderLabel() string { return encoderLabel(r.Encoder) }

func (r VideoRendition) FPS() string { return strconv.FormatFloat(r.FrameRate, 'f', -1, 64) }

func ListVideoRenditions(ctx context.Context, videoID string) ([]VideoRendition, error) {
	var rows []VideoRendition
	err := database.DB.WithContext(ctx).Raw(`
		SELECT r.name, r.width, r.height, r.frame_rate, r.bitrate, r.bandwidth, r.codecs, r.encoder, r.init_size,
			r.init_uploaded_at, r.created_at, coalesce(s.segments, 0) AS segments, coalesce(s.bytes, 0) AS segment_bytes
		FROM media.video_renditions r
		LEFT JOIN LATERAL (
			SELECT count(*) AS segments, sum(size_bytes) AS bytes
			FROM media.video_rendition_segments WHERE video_id = r.video_id AND name = r.name
		) s ON true
		WHERE r.video_id = ? ORDER BY r.height * r.width DESC`, videoID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list renditions of %s: %w", videoID, err)
	}
	return rows, nil
}

// TranscodeStats is the transcoder's backlog and recent throughput across
// every video.
type TranscodeStats struct {
	Waiting         int64
	Queued          int64
	Failed          int64
	TranscodedHour  int64
	FootageHourUS   int64 `gorm:"column:footage_hour_us"`
	OldestWaitingAt *time.Time
	VAAPIVideos     int64 `gorm:"column:vaapi_videos"`
	X264Videos      int64 `gorm:"column:x264_videos"`
}

// Speed is how many seconds of footage the last hour transcoded per second,
// so below 1 the transcoder falls behind footage arriving in real time.
func (s TranscodeStats) Speed() string {
	return strconv.FormatFloat(float64(s.FootageHourUS)/float64(time.Hour.Microseconds()), 'f', 2, 64) + "×"
}

func GetTranscodeStats(ctx context.Context) (*TranscodeStats, error) {
	var stats TranscodeStats
	err := database.DB.WithContext(ctx).Raw(`
		SELECT
			count(*) FILTER (WHERE uploaded_at IS NOT NULL AND transcoded_at IS NULL AND transcode_error IS NULL) AS waiting,
			count(*) FILTER (WHERE transcoded_at IS NULL AND transcode_error IS NULL
				AND transcode_enqueued_at > now() - interval '1 hour') AS queued,
			count(transcode_error) AS failed,
			count(*) FILTER (WHERE transcoded_at > now() - interval '1 hour') AS transcoded_hour,
			coalesce(sum(duration_us) FILTER (WHERE transcoded_at > now() - interval '1 hour'), 0) AS footage_hour_us,
			min(uploaded_at) FILTER (WHERE uploaded_at IS NOT NULL AND transcoded_at IS NULL AND transcode_error IS NULL) AS oldest_waiting_at,
			(SELECT count(DISTINCT video_id) FROM media.video_renditions WHERE encoder = 'vaapi') AS vaapi_videos,
			(SELECT count(DISTINCT video_id) FROM media.video_renditions WHERE encoder = 'x264') AS x264_videos
		FROM media.video_segments`).Scan(&stats).Error
	if err != nil {
		return nil, fmt.Errorf("transcode stats: %w", err)
	}
	return &stats, nil
}
