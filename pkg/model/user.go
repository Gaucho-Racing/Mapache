package model

import "time"

// User is the profile of a user entity. Credentials and sessions stay in auth.
type User struct {
	EntityID   string     `json:"entity_id" gorm:"primaryKey"`
	EntityType EntityType `json:"-"`
	FirstName  string     `json:"first_name"`
	LastName   string     `json:"last_name"`
	AvatarURL  *string    `json:"avatar_url" gorm:"column:avatar_url"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (User) TableName() string { return "core.users" }
