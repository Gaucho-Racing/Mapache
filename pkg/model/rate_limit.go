package model

import "time"

type OrgRateLimit struct {
	OrgID     string    `json:"org_id" gorm:"primaryKey"`
	LimitKey  string    `json:"limit_key" gorm:"primaryKey"`
	PerMinute *int64    `json:"per_minute"`
	Burst     int64     `json:"burst"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (OrgRateLimit) TableName() string { return "core.org_rate_limits" }
