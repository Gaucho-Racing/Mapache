package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/transcoder/storage"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The keys media stores a video under; renditions sit beside the original.
func videoPrefix(v *model.Video) string {
	return fmt.Sprintf("orgs/%s/vehicles/%s/videos/%s", v.OrgID, v.VehicleID, v.ID)
}

func initKey(v *model.Video) string { return videoPrefix(v) + "/init.mp4" }

func segmentKey(v *model.Video, seq int) string {
	return fmt.Sprintf("%s/segments/%08d.m4s", videoPrefix(v), seq)
}

func renditionInitKey(v *model.Video, name string) string {
	return fmt.Sprintf("%s/renditions/%s/init.mp4", videoPrefix(v), name)
}

func renditionSegmentKey(v *model.Video, name string, seq int) string {
	return fmt.Sprintf("%s/renditions/%s/%08d.m4s", videoPrefix(v), name, seq)
}

const (
	initContentType    = "video/mp4"
	segmentContentType = "video/iso.segment"
)

type Deps struct {
	DB      *gorm.DB
	Store   *storage.Store
	Jobs    *queue.Client
	WorkDir string
	Threads int

	VAAPIDevice string
}

// permanentError is a segment that will never encode, so retrying is useless.
type permanentError struct{ reason string }

func (e *permanentError) Error() string { return e.reason }

// Transcode encodes one segment into each of its video's renditions. A
// segment whose last attempt fails, or that can never be encoded, is marked
// so it is not queued again; its renditions then skip it and players fall
// back to the original there.
func (d Deps) Transcode(ctx context.Context, job queue.Job) error {
	var p jobs.TranscodeSegmentPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return d.giveUp(p, fmt.Sprintf("the job payload is malformed: %v", err))
	}
	err := d.transcode(ctx, p)
	var permanent *permanentError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &permanent):
		slog.Warn("segment cannot be transcoded", "video", p.VideoID, "seq", p.Seq, "reason", permanent.reason)
		return d.giveUp(p, permanent.reason)
	case ctx.Err() == nil && job.Attempt >= maxAttempts():
		if markErr := d.giveUp(p, err.Error()); markErr != nil {
			slog.Error("could not mark segment failed", "video", p.VideoID, "seq", p.Seq, "error", markErr)
		}
	}
	return err
}

func maxAttempts() int {
	k, _ := jobs.Lookup(jobs.TranscodeSegment)
	return k.MaxAttempts
}

func (d Deps) giveUp(p jobs.TranscodeSegmentPayload, reason string) error {
	return d.DB.Model(&model.VideoSegment{}).
		Where("video_id = ? AND seq = ? AND transcoded_at IS NULL", p.VideoID, p.Seq).
		Update("transcode_error", reason).Error
}

func (d Deps) transcode(ctx context.Context, p jobs.TranscodeSegmentPayload) error {
	var seg model.VideoSegment
	err := d.DB.WithContext(ctx).Where("video_id = ? AND seq = ?", p.VideoID, p.Seq).Take(&seg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if seg.UploadedAt == nil || seg.TranscodedAt != nil || seg.TranscodeError != nil {
		return nil
	}
	var v model.Video
	if err := d.DB.WithContext(ctx).Where("id = ?", seg.VideoID).Take(&v).Error; err != nil {
		return err
	}
	if v.InitUploadedAt == nil {
		return errors.New("the video's init segment has not arrived")
	}

	dir, err := os.MkdirTemp(d.WorkDir, "transcode-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "source.mp4")
	if err := d.download(ctx, input, initKey(&v), segmentKey(&v, seg.Seq)); err != nil {
		if errors.Is(err, storage.ErrMissing) {
			return &permanentError{"the segment is missing from storage"}
		}
		return err
	}
	src, err := probe(ctx, input)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &permanentError{"the footage could not be read: " + err.Error()}
	}

	if v.RenditionsPlannedAt == nil {
		if err := d.plan(ctx, &v, src, sourceCodecs(input, v.InitSize)); err != nil {
			return err
		}
	}
	var planned Source
	if err := json.Unmarshal(v.Source, &planned); err != nil {
		return fmt.Errorf("read the video's source: %w", err)
	}
	if !src.sameFormat(planned) {
		return &permanentError{"the footage changed format partway through the video"}
	}
	renditions, err := d.claimEncoder(ctx, v.ID, d.preferredEncoder(planned))
	if err != nil {
		return err
	}
	if len(renditions) > 0 {
		encoder := *renditions[0].Encoder
		if encoder == encoderVAAPI && d.VAAPIDevice == "" {
			return errors.New("the video is encoded on a GPU, which this replica lacks")
		}
		if err := encode(ctx, encodeArgs(input, dir, planned, renditions, d.Threads, encoder, d.VAAPIDevice), encoder); err != nil {
			return err
		}
		for _, r := range renditions {
			if err := d.store(ctx, &v, r, seg.Seq, dir); err != nil {
				return err
			}
		}
	}
	return d.DB.WithContext(ctx).Model(&model.VideoSegment{}).
		Where("video_id = ? AND seq = ? AND transcoded_at IS NULL", seg.VideoID, seg.Seq).
		Update("transcoded_at", time.Now()).Error
}

func (d Deps) preferredEncoder(src Source) string {
	if d.VAAPIDevice != "" && src.vaapiReady() {
		return encoderVAAPI
	}
	return encoderX264
}

// claimEncoder fixes which encoder a video's renditions use, since every
// segment of a rendition has to match the init segment its first one wrote.
// The first replica to reach the video picks for all of its renditions at
// once.
func (d Deps) claimEncoder(ctx context.Context, videoID, encoder string) ([]model.VideoRendition, error) {
	db := d.DB.WithContext(ctx)
	if err := db.Model(&model.VideoRendition{}).Where("video_id = ? AND encoder IS NULL", videoID).
		Update("encoder", encoder).Error; err != nil {
		return nil, err
	}
	var renditions []model.VideoRendition
	if err := db.Where("video_id = ?", videoID).Order("height * width DESC").Find(&renditions).Error; err != nil {
		return nil, err
	}
	for _, r := range renditions {
		if r.Encoder == nil || *r.Encoder != *renditions[0].Encoder {
			return nil, fmt.Errorf("video %s has renditions on different encoders", videoID)
		}
	}
	return renditions, nil
}

func (d Deps) download(ctx context.Context, path string, keys ...string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := d.Store.Download(ctx, key, f); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}

// plan fixes a video's renditions from its first segment to be encoded. The
// row lock makes concurrent segments of the same video agree on one plan.
func (d Deps) plan(ctx context.Context, v *model.Video, src Source, codecs string) error {
	return d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", v.ID).Take(v).Error; err != nil {
			return err
		}
		if v.RenditionsPlannedAt != nil {
			return nil
		}
		raw, err := json.Marshal(src)
		if err != nil {
			return err
		}
		for _, r := range planRenditions(src) {
			row := model.VideoRendition{VideoID: v.ID, Name: r.Name, Width: r.Width, Height: r.Height,
				FrameRate: r.FrameRate, Bitrate: r.Bitrate, Bandwidth: r.Bandwidth}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		now := time.Now()
		v.Source, v.RenditionsPlannedAt = raw, &now
		if codecs != "" {
			v.SourceCodecs = &codecs
		}
		return tx.Model(v).Updates(map[string]any{
			"source": raw, "source_codecs": v.SourceCodecs, "renditions_planned_at": now, "updated_at": now,
		}).Error
	})
}

// sourceCodecs reads the original's codecs from the init segment at the
// start of the downloaded file. Players then just try the original, so a
// failure only loses the hint.
func sourceCodecs(path string, initSize *int64) string {
	if initSize == nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	init := make([]byte, *initSize)
	if _, err := io.ReadFull(f, init); err != nil {
		return ""
	}
	codecs, err := codecsOf(init)
	if err != nil {
		slog.Warn("could not read the original's codecs", "error", err)
		return ""
	}
	return codecs
}

// store uploads one rendition of the segment. The first segment encoded
// also writes the rendition's init segment; every encode of a rendition
// produces the same one, so a race between two only writes it twice.
func (d Deps) store(ctx context.Context, v *model.Video, r model.VideoRendition, seq int, dir string) error {
	file, err := os.ReadFile(outputPath(dir, r.Name))
	if err != nil {
		return err
	}
	init, media, err := splitFragmented(file)
	if err != nil {
		return &permanentError{fmt.Sprintf("rendition %s: %v", r.Name, err)}
	}
	if err := d.Store.Upload(ctx, renditionSegmentKey(v, r.Name, seq), segmentContentType, media); err != nil {
		return err
	}
	stored := model.VideoRenditionSegment{VideoID: v.ID, Name: r.Name, Seq: seq, SizeBytes: int64(len(media)), UploadedAt: time.Now()}
	if err := d.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&stored).Error; err != nil {
		return err
	}
	if r.InitUploadedAt != nil {
		return nil
	}
	codecs, err := codecsOf(init)
	if err != nil {
		return fmt.Errorf("rendition %s: %w", r.Name, err)
	}
	if err := d.Store.Upload(ctx, renditionInitKey(v, r.Name), initContentType, init); err != nil {
		return err
	}
	return d.DB.WithContext(ctx).Model(&model.VideoRendition{}).
		Where("video_id = ? AND name = ? AND init_uploaded_at IS NULL", v.ID, r.Name).
		Updates(map[string]any{"codecs": codecs, "init_size": len(init), "init_uploaded_at": time.Now()}).Error
}
