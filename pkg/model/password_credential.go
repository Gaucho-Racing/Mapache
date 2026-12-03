package model

import "time"

type PasswordCredential struct {
	EntityID   string     `json:"entity_id" gorm:"primaryKey"`
	EntityType EntityType `json:"entity_type"`
	Email      string     `json:"email"`
	Hash       string     `json:"-"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (PasswordCredential) TableName() string { return "auth.password_credentials" }
