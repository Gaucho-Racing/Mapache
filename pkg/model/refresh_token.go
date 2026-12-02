package model

import "time"

// RefreshToken is one link in a rotation chain. Every token minted from the
// same login shares a FamilyID, so presenting an already-used token can revoke
// the whole chain.
type RefreshToken struct {
	ID        string     `json:"id" gorm:"primaryKey"`
	EntityID  string     `json:"entity_id"`
	FamilyID  string     `json:"family_id"`
	TokenHash []byte     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (RefreshToken) TableName() string { return "auth.refresh_tokens" }
