package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ptr[T any](v T) *T { return &v }

// DefaultSettings applies to vehicles nobody has tuned.
func DefaultSettings(orgID, vehicleID string) model.SessionSettings {
	return model.SessionSettings{
		VehicleID: vehicleID, OrgID: orgID,
		GapSeconds:        ptr(600),
		StationarySeconds: ptr(300),
		StationaryMeters:  25,
		JumpMeters:        ptr(2000.0),
		MinSeconds:        60,
	}
}

func rulesOf(s model.SessionSettings) Rules {
	r := Rules{StationaryMeters: s.StationaryMeters, Min: int64(s.MinSeconds) * 1000}
	if s.GapSeconds != nil {
		r.Gap = int64(*s.GapSeconds) * 1000
	}
	if s.StationarySeconds != nil {
		r.Stationary = int64(*s.StationarySeconds) * 1000
	}
	if s.JumpMeters != nil {
		r.JumpMeters = *s.JumpMeters
	}
	return r
}

func GetSettings(ctx context.Context, db *gorm.DB, orgID, vehicleID string) (model.SessionSettings, error) {
	var s model.SessionSettings
	err := db.WithContext(ctx).Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultSettings(orgID, vehicleID), nil
	}
	if err != nil {
		return s, fmt.Errorf("get session settings: %w", err)
	}
	return s, nil
}

type SettingsInput struct {
	GapSeconds        *int     `json:"gap_seconds"`
	StationarySeconds *int     `json:"stationary_seconds"`
	StationaryMeters  float64  `json:"stationary_meters"`
	JumpMeters        *float64 `json:"jump_meters"`
	MinSeconds        int      `json:"min_seconds"`
}

const maxRuleSeconds = 7 * 24 * 3600

// SaveSettings stores the vehicle's rules and detects its sessions again
// across all of its data.
func (d Deps) SaveSettings(ctx context.Context, orgID, vehicleID, actorID string, in SettingsInput) (model.SessionSettings, error) {
	for name, v := range map[string]*int{"gap_seconds": in.GapSeconds, "stationary_seconds": in.StationarySeconds} {
		if v != nil && (*v < 1 || *v > maxRuleSeconds) {
			return model.SessionSettings{}, invalid("%s must be between 1 and %d, or null to turn it off", name, maxRuleSeconds)
		}
	}
	switch {
	case in.StationaryMeters <= 0 || in.StationaryMeters > 10_000:
		return model.SessionSettings{}, invalid("stationary_meters must be between 0 and 10000")
	case in.JumpMeters != nil && (*in.JumpMeters <= 0 || *in.JumpMeters > 1_000_000):
		return model.SessionSettings{}, invalid("jump_meters must be between 0 and 1000000, or null to turn it off")
	case in.MinSeconds < 0 || in.MinSeconds > maxRuleSeconds:
		return model.SessionSettings{}, invalid("min_seconds must be between 0 and %d", maxRuleSeconds)
	}
	s := model.SessionSettings{
		VehicleID: vehicleID, OrgID: orgID,
		GapSeconds: in.GapSeconds, StationarySeconds: in.StationarySeconds, StationaryMeters: in.StationaryMeters,
		JumpMeters: in.JumpMeters, MinSeconds: in.MinSeconds,
		UpdatedBy: actorID, UpdatedAt: time.Now().UTC(),
	}
	err := d.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&s).Error
	if err != nil {
		return s, fmt.Errorf("save session settings: %w", err)
	}
	if err := d.EnqueueInfer(ctx, jobs.InferSessionsPayload{OrgID: orgID, VehicleID: vehicleID, Full: true}); err != nil {
		return s, err
	}
	return s, nil
}

func (d Deps) EnqueueInfer(ctx context.Context, p jobs.InferSessionsPayload) error {
	if _, err := d.Jobs.Enqueue(ctx, jobs.InferSessions, p.VehicleID, p); err != nil {
		return fmt.Errorf("enqueue session inference: %w", err)
	}
	return nil
}
