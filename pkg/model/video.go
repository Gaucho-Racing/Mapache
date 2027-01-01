package model

import (
	"encoding/json"
	"time"
)

// Video is one recording a device made for a vehicle. Its init segment and
// numbered segments live in object storage; StartedAt is on the device's
// clock, the same one its signals use.
type Video struct {
	ID             string     `json:"id" gorm:"primaryKey"`
	OrgID          string     `json:"org_id"`
	VehicleID      string     `json:"vehicle_id"`
	DeviceID       string     `json:"device_id"`
	Codec          string     `json:"codec"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	StartedAt      time.Time  `json:"started_at"`
	EndedAt        *time.Time `json:"ended_at"`
	TimedOutAt     *time.Time `json:"timed_out_at"`
	InitSize       *int64     `json:"init_size"`
	InitUploadedAt *time.Time `json:"init_uploaded_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	Source              json.RawMessage `json:"-" gorm:"type:jsonb"`
	SourceCodecs        *string         `json:"-"`
	RenditionsPlannedAt *time.Time      `json:"-"`
}

func (Video) TableName() string { return "media.videos" }

// VideoSegment is one numbered piece of a video. It is pending until storage
// confirms the upload, which sets UploadedAt.
type VideoSegment struct {
	VideoID    string     `json:"video_id" gorm:"primaryKey"`
	Seq        int        `json:"seq" gorm:"primaryKey"`
	StartedAt  time.Time  `json:"started_at"`
	DurationUS int64      `json:"duration_us" gorm:"column:duration_us"`
	SizeBytes  int64      `json:"size_bytes"`
	UploadedAt *time.Time `json:"uploaded_at"`
	CreatedAt  time.Time  `json:"created_at"`

	TranscodeEnqueuedAt *time.Time `json:"-"`
	TranscodedAt        *time.Time `json:"-"`
	TranscodeError      *string    `json:"-"`
}

func (VideoSegment) TableName() string { return "media.video_segments" }

// VideoRendition is a lower quality copy of a video, encoded segment by
// segment as they arrive. Name is its short side, such as 720p.
type VideoRendition struct {
	VideoID        string     `json:"video_id" gorm:"primaryKey"`
	Name           string     `json:"name" gorm:"primaryKey"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	FrameRate      float64    `json:"frame_rate"`
	Bitrate        int        `json:"bitrate"`
	Bandwidth      int        `json:"bandwidth"`
	Codecs         *string    `json:"codecs"`
	Encoder        *string    `json:"encoder"`
	InitSize       *int64     `json:"init_size"`
	InitUploadedAt *time.Time `json:"init_uploaded_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (VideoRendition) TableName() string { return "media.video_renditions" }

// VideoRenditionSegment is one segment of a rendition as it was stored.
type VideoRenditionSegment struct {
	VideoID    string    `json:"video_id" gorm:"primaryKey"`
	Name       string    `json:"name" gorm:"primaryKey"`
	Seq        int       `json:"seq" gorm:"primaryKey"`
	SizeBytes  int64     `json:"size_bytes"`
	UploadedAt time.Time `json:"uploaded_at"`
}

func (VideoRenditionSegment) TableName() string { return "media.video_rendition_segments" }
