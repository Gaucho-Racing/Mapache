package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

// CANSchema is one version a vehicle decodes CAN frames with, from its
// effective time until the next one's.
type CANSchema struct {
	VersionID     string    `json:"version_id"`
	EffectiveFrom time.Time `json:"effective_from"`
}

// VehicleCANSchemas lists a vehicle's CAN Database versions oldest first, for
// ingest to pick the one in effect at each frame's time.
func VehicleCANSchemas(orgID, vehicleID string) ([]CANSchema, error) {
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	var rows []model.VehicleCANDatabase
	err := database.DB.Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Order("effective_from").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list can schemas: %w", err)
	}
	out := make([]CANSchema, len(rows))
	for i, row := range rows {
		out[i] = CANSchema{VersionID: row.VersionID, EffectiveFrom: row.EffectiveFrom}
	}
	return out, nil
}

// CANVersionSource returns a version's DBC file. Versions never change, so
// callers may cache it for as long as they like.
func CANVersionSource(orgID, versionID string) ([]byte, error) {
	var v model.CANDatabaseVersion
	err := database.DB.Select("source").Where("org_id = ? AND id = ?", orgID, versionID).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can version source: %w", err)
	}
	return v.Source, nil
}
