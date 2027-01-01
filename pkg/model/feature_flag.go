package model

import "time"

// FeatureFlag is a flag from pkg/flag that admin has changed. A flag with no
// row is off for everyone and has no targets.
type FeatureFlag struct {
	Key       string    `json:"key" gorm:"primaryKey"`
	Everyone  bool      `json:"everyone"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (FeatureFlag) TableName() string { return "core.feature_flags" }

// FeatureFlagTarget turns a flag on for one email or one organization;
// exactly one of Email and OrgID is set.
type FeatureFlagTarget struct {
	FlagKey string    `json:"flag_key"`
	Email   *string   `json:"email"`
	OrgID   *string   `json:"org_id"`
	AddedAt time.Time `json:"added_at"`
}

func (FeatureFlagTarget) TableName() string { return "core.feature_flag_targets" }
