package model

import "time"

// RefreshToken is single use. Presenting one whose UsedAt is set means the
// token leaked, and its session is revoked.
type RefreshToken struct {
	ID        string     `json:"id" gorm:"primaryKey"`
	SessionID string     `json:"session_id"`
	TokenHash []byte     `json:"-"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (RefreshToken) TableName() string { return "auth.refresh_tokens" }
