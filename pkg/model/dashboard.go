package model

import (
	"encoding/json"
	"time"
)

type DashboardScope string

const (
	DashboardScopePersonal DashboardScope = "personal"
	DashboardScopeTemplate DashboardScope = "template"
)

// Dashboard names no session or vehicle, so one layout opens on any car in
// its organization. Its content lives in insert-only DashboardVersion rows.
// Personal dashboards belong to their owner; templates are published to the
// organization, have no owner and are copied rather than edited by others.
type Dashboard struct {
	ID                string         `json:"id" gorm:"primaryKey"`
	OrgID             string         `json:"org_id"`
	Scope             DashboardScope `json:"scope"`
	OwnerID           *string        `json:"owner_id"`
	Title             string         `json:"title"`
	ForkedFrom        *string        `json:"forked_from"`
	ForkedFromVersion *int           `json:"forked_from_version"`
	ArchivedAt        *time.Time     `json:"archived_at"`
	ArchivedBy        *string        `json:"archived_by"`
	CreatedBy         *string        `json:"created_by"`
	UpdatedBy         *string        `json:"updated_by"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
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

// SavedView is a person's saved view state: which spans, domain, window and
// selection. Without a dashboard it applies to any dashboard in the organization.
type SavedView struct {
	ID          string          `json:"id" gorm:"primaryKey"`
	OrgID       string          `json:"org_id"`
	DashboardID *string         `json:"dashboard_id"`
	OwnerID     string          `json:"owner_id"`
	Name        string          `json:"name"`
	State       json.RawMessage `json:"state"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (SavedView) TableName() string { return "core.saved_views" }

// ShareLink pins a dashboard version and view state frozen to absolute
// values, so it shows the same thing after newer data arrives.
type ShareLink struct {
	ID               string          `json:"id" gorm:"primaryKey"`
	OrgID            string          `json:"org_id"`
	DashboardID      string          `json:"dashboard_id"`
	DashboardVersion int             `json:"dashboard_version"`
	State            json.RawMessage `json:"state"`
	CreatedBy        *string         `json:"created_by"`
	CreatedAt        time.Time       `json:"created_at"`
}

func (ShareLink) TableName() string { return "core.share_links" }
