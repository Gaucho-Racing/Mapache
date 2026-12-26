package model

import "time"

// SignalMapping points one of a vehicle's universal signals at a signal it
// records. Values read through it are source * Scale + Offset.
type SignalMapping struct {
	VehicleID string    `json:"vehicle_id" gorm:"primaryKey"`
	Universal string    `json:"universal" gorm:"primaryKey"`
	OrgID     string    `json:"org_id"`
	Source    string    `json:"source"`
	Scale     float64   `json:"scale"`
	Offset    float64   `json:"offset" gorm:"column:offset"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (SignalMapping) TableName() string { return "signals.mappings" }
