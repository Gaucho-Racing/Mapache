package model

import "time"

// EmailVerification is one code sent to confirm an entity's email address.
// Sending a new code consumes any open one, so at most one is live at a time.
type EmailVerification struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	EntityID   string     `json:"entity_id"`
	Email      string     `json:"email"`
	CodeHash   []byte     `json:"-"`
	Attempts   int        `json:"attempts"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (EmailVerification) TableName() string { return "auth.email_verifications" }
