package model

import "time"

// Session is one login. Its refresh tokens rotate underneath it, but the
// expiry and revocation belong to the session.
type Session struct {
	ID            string        `json:"id" gorm:"primaryKey"`
	EntityID      string        `json:"entity_id"`
	IP            string        `json:"ip" gorm:"column:ip"`
	UserAgent     string        `json:"user_agent"`
	ExpiresAt     time.Time     `json:"expires_at"`
	LastSeenAt    time.Time     `json:"last_seen_at"`
	RevokedAt     *time.Time    `json:"revoked_at"`
	RevokedReason *RevokeReason `json:"revoked_reason"`
	CreatedAt     time.Time     `json:"created_at"`
}

func (Session) TableName() string { return "auth.sessions" }
