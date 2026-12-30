package model

import "time"

// CANDatabase groups the versions of one DBC file. It belongs to an
// organization so several vehicles can decode with it.
type CANDatabase struct {
	ID          string    `json:"id" gorm:"primaryKey"`
	OrgID       string    `json:"org_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedBy   *string   `json:"created_by"`
	UpdatedBy   *string   `json:"updated_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (CANDatabase) TableName() string { return "core.can_databases" }

// CANDatabaseVersion is one uploaded DBC file, never changed once stored.
type CANDatabaseVersion struct {
	ID           string    `json:"id" gorm:"primaryKey"`
	OrgID        string    `json:"org_id"`
	DatabaseID   string    `json:"database_id"`
	Number       int       `json:"number"`
	Note         string    `json:"note"`
	Filename     string    `json:"filename"`
	Source       []byte    `json:"-"`
	SHA256       []byte    `json:"-" gorm:"column:sha256"`
	NodeCount    int       `json:"node_count"`
	MessageCount int       `json:"message_count"`
	SignalCount  int       `json:"signal_count"`
	WarningCount int       `json:"warning_count"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

func (CANDatabaseVersion) TableName() string { return "core.can_database_versions" }

// VehicleCANDatabase says which version a vehicle decodes with from
// EffectiveFrom until the next assignment's EffectiveFrom.
type VehicleCANDatabase struct {
	ID            string    `json:"id" gorm:"primaryKey"`
	OrgID         string    `json:"org_id"`
	VehicleID     string    `json:"vehicle_id"`
	VersionID     string    `json:"version_id"`
	EffectiveFrom time.Time `json:"effective_from"`
	CreatedBy     *string   `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

func (VehicleCANDatabase) TableName() string { return "core.vehicle_can_databases" }
