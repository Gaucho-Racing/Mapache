package model

import "time"

type Organization struct {
	ID        string    `json:"id" gorm:"primaryKey"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	LogoURL   *string   `json:"logo_url" gorm:"column:logo_url"`
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Organization) TableName() string { return "core.organizations" }

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
	RoleViewer Role = "viewer"
)

// Membership grants an entity a role in an organization. Service accounts can
// be members of exactly one organization and never owners.
type Membership struct {
	OrgID      string     `json:"org_id" gorm:"primaryKey"`
	EntityID   string     `json:"entity_id" gorm:"primaryKey"`
	EntityType EntityType `json:"entity_type"`
	Role       Role       `json:"role"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Membership) TableName() string { return "core.memberships" }

// Invite is accepted by presenting its secret token. Only a SHA-256 hash of
// the token is stored.
type Invite struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	OrgID      string     `json:"org_id"`
	Email      string     `json:"email"`
	Role       Role       `json:"role"`
	TokenHash  []byte     `json:"-"`
	InvitedBy  *string    `json:"invited_by"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
	AcceptedBy *string    `json:"accepted_by"`
	RevokedAt  *time.Time `json:"revoked_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (Invite) TableName() string { return "core.invites" }
