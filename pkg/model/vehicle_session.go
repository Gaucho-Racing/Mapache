package model

import "time"

type SessionOrigin string

const (
	SessionInferred SessionOrigin = "inferred"
	SessionManual   SessionOrigin = "manual"
)

// VehicleSession is a stretch of one vehicle's data, found by inference or
// marked by hand. Inference leaves it alone once Locked.
type VehicleSession struct {
	ID          string        `json:"id" gorm:"primaryKey"`
	OrgID       string        `json:"org_id"`
	VehicleID   string        `json:"vehicle_id"`
	Name        string        `json:"name"`
	Origin      SessionOrigin `json:"origin"`
	StartedAt   time.Time     `json:"started_at"`
	EndedAt     time.Time     `json:"ended_at"`
	DistanceM   *float64      `json:"distance_m"`
	MaxSpeed    *float64      `json:"max_speed"`
	CreatedBy   *string       `json:"created_by"`
	EditedAt    *time.Time    `json:"edited_at"`
	EditedBy    *string       `json:"edited_by"`
	DismissedAt *time.Time    `json:"dismissed_at"`
	DismissedBy *string       `json:"dismissed_by"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

func (VehicleSession) TableName() string { return "sessions.sessions" }

func (s VehicleSession) Locked() bool {
	return s.Origin == SessionManual || s.EditedAt != nil || s.DismissedAt != nil
}

// SessionSettings tunes how a vehicle's sessions are detected. A nil rule is
// turned off.
type SessionSettings struct {
	VehicleID         string    `json:"vehicle_id" gorm:"primaryKey"`
	OrgID             string    `json:"org_id"`
	GapSeconds        *int      `json:"gap_seconds"`
	StationarySeconds *int      `json:"stationary_seconds"`
	StationaryMeters  float64   `json:"stationary_meters"`
	JumpMeters        *float64  `json:"jump_meters"`
	MinSeconds        int       `json:"min_seconds"`
	UpdatedBy         string    `json:"updated_by"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (SessionSettings) TableName() string { return "sessions.settings" }
