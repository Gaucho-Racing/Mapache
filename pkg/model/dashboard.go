package model

import (
	"encoding/json"
	"time"
)

// Dashboard names no session or vehicle, so one layout opens on any car in
// its organization. Every member can see it; people who can create
// dashboards can edit it unless it is restricted. Its content lives in
// insert-only DashboardVersion rows.
type Dashboard struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	OrgID      string     `json:"org_id"`
	Title      string     `json:"title"`
	Restricted bool       `json:"restricted"`
	ArchivedAt *time.Time `json:"archived_at"`
	ArchivedBy *string    `json:"archived_by"`
	CreatedBy  *string    `json:"created_by"`
	UpdatedBy  *string    `json:"updated_by"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Dashboard) TableName() string { return "core.dashboards" }

// DashboardVersion is never updated; the current version is the highest one.
type DashboardVersion struct {
	DashboardID string          `json:"dashboard_id" gorm:"primaryKey"`
	Version     int             `json:"version" gorm:"primaryKey;autoIncrement:false"`
	Doc         json.RawMessage `json:"doc"`
	DocSchema   int             `json:"doc_schema"`
	Message     string          `json:"message"`
	CreatedBy   *string         `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
}

func (DashboardVersion) TableName() string { return "core.dashboard_versions" }

// DashboardEditor lets a member edit a restricted dashboard.
type DashboardEditor struct {
	DashboardID string    `json:"dashboard_id" gorm:"primaryKey"`
	OrgID       string    `json:"org_id"`
	EntityID    string    `json:"entity_id" gorm:"primaryKey"`
	AddedBy     *string   `json:"added_by"`
	AddedAt     time.Time `json:"added_at"`
}

func (DashboardEditor) TableName() string { return "core.dashboard_editors" }
