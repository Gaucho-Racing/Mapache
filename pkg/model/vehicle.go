package model

import "time"

// Vehicle belongs to one organization for its whole life, since telemetry
// rows copy its org_id. Archived vehicles stay readable but cannot change.
type Vehicle struct {
	ID          string     `json:"id" gorm:"primaryKey"`
	OrgID       string     `json:"org_id"`
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedBy   *string    `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Vehicle) TableName() string { return "core.vehicles" }
