package model

import "time"

// APIKey lets a device or service account exchange "<id>.<secret>" for an
// access token. Only a SHA-256 of the secret is stored.
type APIKey struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	EntityID   string     `json:"entity_id"`
	EntityType EntityType `json:"entity_type"`
	TokenHash  []byte     `json:"-"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	RevokedBy  *string    `json:"revoked_by"`
	CreatedBy  *string    `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (APIKey) TableName() string { return "auth.api_keys" }
