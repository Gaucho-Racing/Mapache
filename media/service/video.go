package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/media/config"
	"github.com/gaucho-racing/mapache/media/database"
	"github.com/gaucho-racing/mapache/media/storage"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

var (
	ErrVideoNotFound     = errors.New("video not found")
	ErrSegmentNotFound   = errors.New("segment not found")
	ErrRenditionNotFound = errors.New("rendition not found")
)

// ValidationError is a request the client must change before retrying.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

// ConflictError is a request that does not fit the video's current state.
type ConflictError struct{ Message string }

func (e *ConflictError) Error() string { return e.Message }

const (
	initContentType    = "video/mp4"
	segmentContentType = "video/iso.segment"
)

var minTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

func InitKey(v *model.Video) string {
	return fmt.Sprintf("orgs/%s/vehicles/%s/videos/%s/init.mp4", v.OrgID, v.VehicleID, v.ID)
}

func SegmentKey(v *model.Video, seq int) string {
	return fmt.Sprintf("orgs/%s/vehicles/%s/videos/%s/segments/%08d.m4s", v.OrgID, v.VehicleID, v.ID, seq)
}

func renditionInitKey(v *model.Video, name string) string {
	return fmt.Sprintf("orgs/%s/vehicles/%s/videos/%s/renditions/%s/init.mp4", v.OrgID, v.VehicleID, v.ID, name)
}

func renditionSegmentKey(v *model.Video, name string, seq int) string {
	return fmt.Sprintf("orgs/%s/vehicles/%s/videos/%s/renditions/%s/%08d.m4s", v.OrgID, v.VehicleID, v.ID, name, seq)
}

func fromMicros(us int64) time.Time {
	return time.UnixMicro(us).UTC()
}

type CreateVideoInput struct {
	StartedAtUS int64  `json:"started_at_us"`
	Codec       string `json:"codec"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

// CreateVideo starts a video for the device and vehicle the credential
// belongs to; nothing in the body can pick another.
func CreateVideo(up *credential.Uploader, in CreateVideoInput) (*model.Video, error) {
	startedAt := fromMicros(in.StartedAtUS)
	switch {
	case startedAt.Before(minTime):
		return nil, &ValidationError{"started_at_us must be Unix microseconds after 2000"}
	case in.Codec != "h264" && in.Codec != "hevc":
		return nil, &ValidationError{"codec must be h264 or hevc"}
	case in.Width < 1 || in.Width > 8192 || in.Height < 1 || in.Height > 8192:
		return nil, &ValidationError{"width and height must be between 1 and 8192"}
	}
	v := &model.Video{
		ID: id.New(id.Video), OrgID: up.OrgID, VehicleID: up.VehicleID, DeviceID: up.DeviceID,
		Codec: in.Codec, Width: in.Width, Height: in.Height, StartedAt: startedAt,
	}
	if err := database.DB.Create(v).Error; err != nil {
		return nil, err
	}
	return v, nil
}

// deviceVideo finds a video the credential's device recorded for its vehicle.
func deviceVideo(db *gorm.DB, up *credential.Uploader, videoID string) (*model.Video, error) {
	var v model.Video
	err := db.Where("id = ? AND org_id = ? AND vehicle_id = ? AND device_id = ?", videoID, up.OrgID, up.VehicleID, up.DeviceID).
		Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrVideoNotFound
	}
	return &v, err
}

type InitInput struct {
	SizeBytes int64 `json:"size_bytes"`
}

func RequestInitUpload(ctx context.Context, store *storage.Store, up *credential.Uploader, videoID string, in InitInput) (*storage.Upload, error) {
	if in.SizeBytes < 1 || in.SizeBytes > config.MaxInitBytes {
		return nil, &ValidationError{fmt.Sprintf("size_bytes must be between 1 and %d", config.MaxInitBytes)}
	}
	v, err := deviceVideo(database.DB, up, videoID)
	if err != nil {
		return nil, err
	}
	res := database.DB.Model(&model.Video{}).Where("id = ? AND init_uploaded_at IS NULL", v.ID).
		Updates(map[string]any{"init_size": in.SizeBytes, "updated_at": time.Now()})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, &ConflictError{"the init segment is already uploaded"}
	}
	return store.PresignPut(ctx, InitKey(v), initContentType, in.SizeBytes, config.UploadURLExpiry)
}

func CompleteInitUpload(ctx context.Context, store *storage.Store, up *credential.Uploader, videoID string) (*model.Video, error) {
	v, err := deviceVideo(database.DB, up, videoID)
	if err != nil {
		return nil, err
	}
	if v.InitUploadedAt != nil {
		return v, nil
	}
	if v.InitSize == nil {
		return nil, &ConflictError{"request an upload for the init segment first"}
	}
	if err := checkUploaded(ctx, store, InitKey(v), *v.InitSize, "the init segment"); err != nil {
		return nil, err
	}
	now := time.Now()
	if err := database.DB.Model(v).Updates(map[string]any{"init_uploaded_at": now, "updated_at": now}).Error; err != nil {
		return nil, err
	}
	v.InitUploadedAt, v.UpdatedAt = &now, now
	return v, nil
}

type SegmentInput struct {
	StartedAtUS int64 `json:"started_at_us"`
	DurationUS  int64 `json:"duration_us"`
	SizeBytes   int64 `json:"size_bytes"`
}

// RequestSegmentUpload records a segment and presigns its upload. Asking
// again before it is uploaded replaces what was declared, so a client can
// retry with a fresh URL.
func RequestSegmentUpload(ctx context.Context, store *storage.Store, up *credential.Uploader, videoID string, seq int, in SegmentInput) (*storage.Upload, error) {
	startedAt := fromMicros(in.StartedAtUS)
	switch {
	case seq < 0 || seq > config.MaxSegmentSeq:
		return nil, &ValidationError{fmt.Sprintf("segment number must be between 0 and %d", config.MaxSegmentSeq)}
	case startedAt.Before(minTime):
		return nil, &ValidationError{"started_at_us must be Unix microseconds after 2000"}
	case in.DurationUS < 1 || in.DurationUS > config.MaxSegmentDuration.Microseconds():
		return nil, &ValidationError{fmt.Sprintf("duration_us must be between 1 and %d", config.MaxSegmentDuration.Microseconds())}
	case in.SizeBytes < 1 || in.SizeBytes > config.MaxSegmentBytes:
		return nil, &ValidationError{fmt.Sprintf("size_bytes must be between 1 and %d", config.MaxSegmentBytes)}
	}
	v, err := deviceVideo(database.DB, up, videoID)
	if err != nil {
		return nil, err
	}
	res := database.DB.Exec(`
		INSERT INTO media.video_segments (video_id, seq, started_at, duration_us, size_bytes)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (video_id, seq) DO UPDATE
		SET started_at = EXCLUDED.started_at, duration_us = EXCLUDED.duration_us, size_bytes = EXCLUDED.size_bytes
		WHERE media.video_segments.uploaded_at IS NULL`,
		v.ID, seq, startedAt, in.DurationUS, in.SizeBytes)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, &ConflictError{fmt.Sprintf("segment %d is already uploaded", seq)}
	}
	if err := database.DB.Exec(`UPDATE media.videos SET updated_at = now() WHERE id = ?`, v.ID).Error; err != nil {
		return nil, err
	}
	return store.PresignPut(ctx, SegmentKey(v, seq), segmentContentType, in.SizeBytes, config.UploadURLExpiry)
}

func CompleteSegmentUpload(ctx context.Context, store *storage.Store, up *credential.Uploader, videoID string, seq int) (*model.VideoSegment, error) {
	v, err := deviceVideo(database.DB, up, videoID)
	if err != nil {
		return nil, err
	}
	var seg model.VideoSegment
	err = database.DB.Where("video_id = ? AND seq = ?", v.ID, seq).Take(&seg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSegmentNotFound
	}
	if err != nil {
		return nil, err
	}
	if seg.UploadedAt != nil {
		return &seg, nil
	}
	if err := checkUploaded(ctx, store, SegmentKey(v, seq), seg.SizeBytes, fmt.Sprintf("segment %d", seq)); err != nil {
		return nil, err
	}
	now := time.Now()
	segEnd := seg.StartedAt.Add(time.Duration(seg.DurationUS) * time.Microsecond)
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		err := tx.Model(&model.VideoSegment{}).Where("video_id = ? AND seq = ? AND uploaded_at IS NULL", seg.VideoID, seg.Seq).
			Update("uploaded_at", now).Error
		if err != nil {
			return err
		}
		// A segment backfilled after media timed the video out extends it.
		return tx.Exec(`
			UPDATE media.videos
			SET updated_at = ?, ended_at = CASE WHEN timed_out_at IS NULL THEN ended_at ELSE GREATEST(ended_at, ?) END
			WHERE id = ?`, now, segEnd, v.ID).Error
	})
	if err != nil {
		return nil, err
	}
	seg.UploadedAt = &now
	return &seg, nil
}

func checkUploaded(ctx context.Context, store *storage.Store, key string, want int64, what string) error {
	size, err := store.Size(ctx, key)
	if errors.Is(err, storage.ErrMissing) {
		return &ConflictError{what + " has not been uploaded"}
	}
	if err != nil {
		return err
	}
	if size != want {
		return &ConflictError{fmt.Sprintf("%s is %d bytes but %d were declared; request a new upload", what, size, want)}
	}
	return nil
}

type FinishInput struct {
	EndedAtUS int64 `json:"ended_at_us"`
}

// FinishVideo marks the end of recording. Segments recorded before the end
// can still be uploaded afterwards, so a phone can backfill over Wi-Fi. A
// device's own end replaces one media set when it timed the video out.
func FinishVideo(up *credential.Uploader, videoID string, in FinishInput) (*model.Video, error) {
	v, err := deviceVideo(database.DB, up, videoID)
	if err != nil {
		return nil, err
	}
	endedAt := fromMicros(in.EndedAtUS)
	if endedAt.Before(v.StartedAt) {
		return nil, &ValidationError{"ended_at_us must not be before the video started"}
	}
	if v.EndedAt != nil && v.TimedOutAt == nil {
		return v, nil
	}
	now := time.Now()
	res := database.DB.Model(&model.Video{}).Where("id = ? AND (ended_at IS NULL OR timed_out_at IS NOT NULL)", v.ID).
		Updates(map[string]any{"ended_at": endedAt, "timed_out_at": nil, "updated_at": now})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return deviceVideo(database.DB, up, videoID)
	}
	v.EndedAt, v.TimedOutAt, v.UpdatedAt = &endedAt, nil, now
	return v, nil
}

// VideoSummary is a video as members see it, with what has arrived so far.
type VideoSummary struct {
	model.Video
	Recording        bool  `json:"recording"`
	SegmentsUploaded int   `json:"segments_uploaded"`
	DurationUS       int64 `json:"duration_us" gorm:"column:duration_us"`
}

const summarySelect = `
	SELECT v.*, v.ended_at IS NULL AS recording,
		COUNT(s.seq) FILTER (WHERE s.uploaded_at IS NOT NULL) AS segments_uploaded,
		COALESCE(SUM(s.duration_us) FILTER (WHERE s.uploaded_at IS NOT NULL), 0) AS duration_us
	FROM media.videos v
	LEFT JOIN media.video_segments s ON s.video_id = v.id`

type VideoFilter struct {
	// Before is the started_at of the last video on the previous page.
	Before *time.Time
	// From and To keep videos overlapping that span; one still recording
	// overlaps everything after its start.
	From, To *time.Time
	Limit    int
}

// ListVideos pages a vehicle's videos newest first.
func ListVideos(orgID, vehicleID string, f VideoFilter) ([]VideoSummary, error) {
	before, limit := f.Before, f.Limit
	if limit < 1 || limit > config.MaxVideosPerPage {
		limit = config.MaxVideosPerPage
	}
	query := summarySelect + ` WHERE v.org_id = ? AND v.vehicle_id = ?`
	args := []any{orgID, vehicleID}
	if before != nil {
		query += ` AND v.started_at < ?`
		args = append(args, *before)
	}
	if f.From != nil {
		query += ` AND (v.ended_at IS NULL OR v.ended_at > ?)`
		args = append(args, *f.From)
	}
	if f.To != nil {
		query += ` AND v.started_at < ?`
		args = append(args, *f.To)
	}
	query += ` GROUP BY v.id ORDER BY v.started_at DESC LIMIT ?`
	args = append(args, limit)
	videos := []VideoSummary{}
	return videos, database.DB.Raw(query, args...).Scan(&videos).Error
}

func GetVideo(orgID, videoID string) (*VideoSummary, error) {
	var videos []VideoSummary
	err := database.DB.Raw(summarySelect+` WHERE v.org_id = ? AND v.id = ? GROUP BY v.id`, orgID, videoID).Scan(&videos).Error
	if err != nil {
		return nil, err
	}
	if len(videos) == 0 {
		return nil, ErrVideoNotFound
	}
	return &videos[0], nil
}

// OriginalPlaylist names the variant that plays the footage as uploaded.
const OriginalPlaylist = "original"

func playableVideo(orgID, videoID string) (*model.Video, error) {
	var v model.Video
	err := database.DB.Where("org_id = ? AND id = ?", orgID, videoID).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrVideoNotFound
	}
	if err != nil {
		return nil, err
	}
	if v.InitUploadedAt == nil {
		return nil, &ConflictError{"this video has no footage yet"}
	}
	return &v, nil
}

func readyRenditions(videoID string) ([]model.VideoRendition, error) {
	var renditions []model.VideoRendition
	err := database.DB.Where("video_id = ? AND init_uploaded_at IS NOT NULL", videoID).
		Order("height * width DESC").Find(&renditions).Error
	return renditions, err
}

// Playlist is what players open. Once a video has lower quality renditions
// it is a multivariant playlist offering them and the original, so players
// can pick one for their connection; until then it plays the original.
func Playlist(ctx context.Context, store *storage.Store, orgID, videoID string) (string, error) {
	v, err := playableVideo(orgID, videoID)
	if err != nil {
		return "", err
	}
	renditions, err := readyRenditions(v.ID)
	if err != nil {
		return "", err
	}
	if len(renditions) == 0 {
		return mediaPlaylist(ctx, store, v, nil)
	}

	// The source as the transcoder found it, which beats the size the device
	// declared.
	source := struct {
		Width     int    `json:"width"`
		Height    int    `json:"height"`
		Rotation  int    `json:"rotation"`
		FrameRate string `json:"frame_rate"`
	}{Width: v.Width, Height: v.Height}
	if len(v.Source) > 0 {
		_ = json.Unmarshal(v.Source, &source)
	}
	if r := ((source.Rotation % 360) + 360) % 360; r == 90 || r == 270 {
		source.Width, source.Height = source.Height, source.Width
	}
	var peak int64
	err = database.DB.Raw(`
		SELECT COALESCE(MAX(size_bytes * 8000000 / duration_us), 0) FROM media.video_segments
		WHERE video_id = ? AND uploaded_at IS NOT NULL`, v.ID).Scan(&peak).Error
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	for _, r := range renditions {
		fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,CODECS=%q,RESOLUTION=%dx%d,FRAME-RATE=%.3f\nplaylists/%s.m3u8\n",
			r.Bandwidth, *r.Codecs, r.Width, r.Height, r.FrameRate, r.Name)
	}
	fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d", max(peak, 1))
	if v.SourceCodecs != nil {
		fmt.Fprintf(&b, ",CODECS=%q", *v.SourceCodecs)
	}
	fmt.Fprintf(&b, ",RESOLUTION=%dx%d", source.Width, source.Height)
	if rate := frameRate(source.FrameRate); rate > 0 {
		fmt.Fprintf(&b, ",FRAME-RATE=%.3f", rate)
	}
	fmt.Fprintf(&b, "\nplaylists/%s.m3u8\n", OriginalPlaylist)
	return b.String(), nil
}

// VariantPlaylist is one variant of a multivariant playlist: the original,
// or a rendition by name.
func VariantPlaylist(ctx context.Context, store *storage.Store, orgID, videoID, name string) (string, error) {
	v, err := playableVideo(orgID, videoID)
	if err != nil {
		return "", err
	}
	if name == OriginalPlaylist {
		return mediaPlaylist(ctx, store, v, nil)
	}
	var r model.VideoRendition
	err = database.DB.Where("video_id = ? AND name = ? AND init_uploaded_at IS NOT NULL", v.ID, name).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrRenditionNotFound
	}
	if err != nil {
		return "", err
	}
	return mediaPlaylist(ctx, store, v, &r)
}

func frameRate(s string) float64 {
	num, den, ok := strings.Cut(s, "/")
	if !ok {
		den = "1"
	}
	n, err1 := strconv.ParseFloat(num, 64)
	d, err2 := strconv.ParseFloat(den, 64)
	if err1 != nil || err2 != nil || n <= 0 || d <= 0 {
		return 0
	}
	return n / d
}

// mediaPlaylist renders the original, or a rendition of it, as an HLS event
// playlist of the segments that have arrived, each stamped with its
// wall-clock start so players can line it up with signals. A missing segment
// becomes a discontinuity, and the playlist ends once recording has finished.
// Every variant lists the same segments; one a rendition does not have yet
// is a gap, which players fill from another variant.
func mediaPlaylist(ctx context.Context, store *storage.Store, v *model.Video, r *model.VideoRendition) (string, error) {
	var segments []model.VideoSegment
	if err := database.DB.Where("video_id = ? AND uploaded_at IS NOT NULL", v.ID).Order("seq").Find(&segments).Error; err != nil {
		return "", err
	}

	target := int64(1)
	for _, s := range segments {
		target = max(target, (s.DurationUS+999_999)/1_000_000)
	}
	mapKey := InitKey(v)
	if r != nil {
		mapKey = renditionInitKey(v, r.Name)
	}
	initURL, err := store.PresignGet(ctx, mapKey, config.PlaybackURLExpiry)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-PLAYLIST-TYPE:EVENT\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	fmt.Fprintf(&b, "#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n", target)
	fmt.Fprintf(&b, "#EXT-X-MAP:URI=%q\n", initURL)
	for i, s := range segments {
		if i > 0 && s.Seq != segments[i-1].Seq+1 {
			b.WriteString("#EXT-X-DISCONTINUITY\n")
		}
		fmt.Fprintf(&b, "#EXT-X-PROGRAM-DATE-TIME:%s\n", s.StartedAt.UTC().Format("2006-01-02T15:04:05.000Z"))
		fmt.Fprintf(&b, "#EXTINF:%.6f,\n", float64(s.DurationUS)/1e6)
		if r != nil && s.TranscodedAt == nil {
			fmt.Fprintf(&b, "#EXT-X-GAP\nmissing/%08d.m4s\n", s.Seq)
			continue
		}
		key := SegmentKey(v, s.Seq)
		if r != nil {
			key = renditionSegmentKey(v, r.Name, s.Seq)
		}
		segURL, err := store.PresignGet(ctx, key, config.PlaybackURLExpiry)
		if err != nil {
			return "", err
		}
		b.WriteString(segURL + "\n")
	}
	if v.EndedAt != nil {
		b.WriteString("#EXT-X-ENDLIST\n")
	}
	return b.String(), nil
}
