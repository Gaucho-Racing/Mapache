package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/signal"
	"github.com/gaucho-racing/mapache/signals/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SessionSignals are the universal signals session detection reads.
var SessionSignals = []string{signal.GPSLatitude, signal.GPSLongitude, signal.GPSSpeed}

// Source is what a universal signal reads for one vehicle.
type Source struct {
	Name   string  `json:"source"`
	Scale  float64 `json:"scale"`
	Offset float64 `json:"offset"`
}

func (s Source) apply(v float64) float64 { return v*s.Scale + s.Offset }

type UniversalView struct {
	signal.Universal
	Source
	Custom    bool       `json:"custom"`
	UpdatedBy string     `json:"updated_by,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

func ListUniversal(ctx context.Context, orgID, vehicleID string) ([]UniversalView, error) {
	var rows []model.SignalMapping
	err := database.DB.WithContext(ctx).Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list mappings: %w", err)
	}
	byName := make(map[string]model.SignalMapping, len(rows))
	for _, r := range rows {
		byName[r.Universal] = r
	}
	views := make([]UniversalView, len(signal.UniversalCatalog))
	for i, u := range signal.UniversalCatalog {
		views[i] = UniversalView{Universal: u, Source: Source{Name: u.Default, Scale: 1}}
		if m, ok := byName[u.Name]; ok {
			at := m.UpdatedAt
			views[i].Source = Source{Name: m.Source, Scale: m.Scale, Offset: m.Offset}
			views[i].Custom, views[i].UpdatedBy, views[i].UpdatedAt = true, m.UpdatedBy, &at
		}
	}
	return views, nil
}

// Sources resolves names for one vehicle. Universal names follow the
// vehicle's mappings; any other name reads itself unchanged.
func Sources(ctx context.Context, orgID, vehicleID string, names []string) (map[string]Source, error) {
	out := make(map[string]Source, len(names))
	var universal []string
	for _, n := range names {
		if !signal.IsUniversal(n) {
			if err := signal.ValidateName(n); err != nil {
				return nil, invalid("%s: %v", n, err)
			}
			out[n] = Source{Name: n, Scale: 1}
			continue
		}
		u, ok := signal.LookupUniversal(n)
		if !ok {
			return nil, invalid("%s: %v", n, ErrUnknownUniversal)
		}
		out[n] = Source{Name: u.Default, Scale: 1}
		universal = append(universal, n)
	}
	if len(universal) == 0 {
		return out, nil
	}
	var rows []model.SignalMapping
	err := database.DB.WithContext(ctx).
		Where("org_id = ? AND vehicle_id = ? AND universal IN ?", orgID, vehicleID, universal).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load mappings: %w", err)
	}
	for _, m := range rows {
		out[m.Universal] = Source{Name: m.Source, Scale: m.Scale, Offset: m.Offset}
	}
	return out, nil
}

type MappingInput struct {
	Source string   `json:"source"`
	Scale  *float64 `json:"scale"`
	Offset *float64 `json:"offset"`
}

func SetMapping(ctx context.Context, orgID, vehicleID, universal, actorID string, in MappingInput) (*UniversalView, error) {
	if _, ok := signal.LookupUniversal(universal); !ok {
		return nil, ErrUnknownUniversal
	}
	m := model.SignalMapping{
		VehicleID: vehicleID, Universal: universal, OrgID: orgID,
		Source: strings.TrimSpace(in.Source), Scale: 1, UpdatedBy: actorID, UpdatedAt: time.Now().UTC(),
	}
	if err := signal.ValidateName(m.Source); err != nil {
		return nil, invalid("source: %v", err)
	}
	if in.Scale != nil {
		m.Scale = *in.Scale
	}
	if in.Offset != nil {
		m.Offset = *in.Offset
	}
	if m.Scale == 0 || math.IsNaN(m.Scale) || math.IsInf(m.Scale, 0) {
		return nil, invalid("scale must be a finite number other than 0")
	}
	if math.IsNaN(m.Offset) || math.IsInf(m.Offset, 0) {
		return nil, invalid("offset must be a finite number")
	}
	err := database.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "vehicle_id"}, {Name: "universal"}},
		DoUpdates: clause.AssignmentColumns([]string{"source", "scale", "offset", "updated_by", "updated_at"}),
	}).Create(&m).Error
	if err != nil {
		return nil, fmt.Errorf("save mapping: %w", err)
	}
	return findView(ctx, orgID, vehicleID, universal)
}

func ResetMapping(ctx context.Context, orgID, vehicleID, universal string) (*UniversalView, error) {
	if _, ok := signal.LookupUniversal(universal); !ok {
		return nil, ErrUnknownUniversal
	}
	err := database.DB.WithContext(ctx).
		Where("org_id = ? AND vehicle_id = ? AND universal = ?", orgID, vehicleID, universal).
		Delete(&model.SignalMapping{}).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("reset mapping: %w", err)
	}
	return findView(ctx, orgID, vehicleID, universal)
}

func findView(ctx context.Context, orgID, vehicleID, universal string) (*UniversalView, error) {
	views, err := ListUniversal(ctx, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.Universal.Name == universal {
			return &v, nil
		}
	}
	return nil, ErrUnknownUniversal
}
