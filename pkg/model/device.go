package model

import "time"

// DeviceKind is what is uploading: Mapache Mobile, our TCM, Mapache Wingest on
// a Windows PC, or a third-party device a team built or bought.
type DeviceKind string

const (
	DeviceKindMobile  DeviceKind = "mobile"
	DeviceKindTCM     DeviceKind = "tcm"
	DeviceKindCustom  DeviceKind = "custom"
	DeviceKindWingest DeviceKind = "wingest"
)

// Device is an uploader owned by an organization, such as a phone running
// Mapache Mobile or a TCM. It is an entity, so uploads attribute to it.
type Device struct {
	EntityID   string     `json:"id" gorm:"primaryKey"`
	EntityType EntityType `json:"-"`
	OrgID      string     `json:"org_id"`
	Kind       DeviceKind `json:"kind"`
	Name       string     `json:"name"`
	// HardwareID is set only on mobile and wingest devices and is unique per
	// organization.
	HardwareID *string   `json:"hardware_id"`
	CreatedBy  *string   `json:"created_by"`
	UpdatedBy  *string   `json:"updated_by"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Device) TableName() string { return "core.devices" }

// DeviceVehicle connects a device to a vehicle it uploads for. Each
// connection has its own API key, so a key only ever uploads for one car.
type DeviceVehicle struct {
	OrgID          string     `json:"org_id"`
	DeviceID       string     `json:"device_id" gorm:"primaryKey"`
	VehicleID      string     `json:"vehicle_id" gorm:"primaryKey"`
	APIKeyID       string     `json:"api_key_id" gorm:"column:api_key_id"`
	KafkaEnabledAt *time.Time `json:"kafka_enabled_at"`
	CreatedBy      *string    `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (DeviceVehicle) TableName() string { return "core.device_vehicles" }
