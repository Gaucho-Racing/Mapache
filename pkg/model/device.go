package model

import "time"

// Device is an uploader bound to one vehicle for its whole life, such as the
// car's TCM. It is an entity, so uploads attribute to it like any caller.
type Device struct {
	EntityID   string     `json:"id" gorm:"primaryKey"`
	EntityType EntityType `json:"-"`
	OrgID      string     `json:"org_id"`
	VehicleID  string     `json:"vehicle_id"`
	Name       string     `json:"name"`
	CreatedBy  *string    `json:"created_by"`
	UpdatedBy  *string    `json:"updated_by"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Device) TableName() string { return "core.devices" }
