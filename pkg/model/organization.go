package model

import "time"

type Organization struct {
	ID        string    `json:"id" gorm:"primaryKey"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	LogoURL   *string   `json:"logo_url" gorm:"column:logo_url"`
	Units     string    `json:"units" gorm:"default:metric"`
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Organization) TableName() string { return "core.organizations" }

// Role is a named, user-facing bundle of permissions. Access is evaluated
// against the union of permissions across all of a member's roles. Each
// organization has one system role, which implicitly grants every permission
// and cannot be edited or deleted.
type Role struct {
	ID          string    `json:"id" gorm:"primaryKey"`
	OrgID       string    `json:"org_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	System      bool      `json:"system"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Role) TableName() string { return "core.roles" }

type RolePermission struct {
	RoleID     string `json:"role_id" gorm:"primaryKey"`
	Permission string `json:"permission" gorm:"primaryKey"`
}

func (RolePermission) TableName() string { return "core.role_permissions" }

// Membership places an entity in an organization. Service accounts can be
// members of exactly one organization.
type Membership struct {
	OrgID      string     `json:"org_id" gorm:"primaryKey"`
	EntityID   string     `json:"entity_id" gorm:"primaryKey"`
	EntityType EntityType `json:"entity_type"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (Membership) TableName() string { return "core.memberships" }

type MembershipRole struct {
	OrgID     string    `json:"org_id" gorm:"primaryKey"`
	EntityID  string    `json:"entity_id" gorm:"primaryKey"`
	RoleID    string    `json:"role_id" gorm:"primaryKey"`
	CreatedAt time.Time `json:"created_at"`
}

func (MembershipRole) TableName() string { return "core.membership_roles" }

// Invite is sent to an email address and accepted by the user whose verified
// email matches it.
type Invite struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	OrgID      string     `json:"org_id"`
	Email      string     `json:"email"`
	InvitedBy  *string    `json:"invited_by"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
	AcceptedBy *string    `json:"accepted_by"`
	RevokedAt  *time.Time `json:"revoked_at"`
	DeclinedAt *time.Time `json:"declined_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (Invite) TableName() string { return "core.invites" }

type InviteRole struct {
	OrgID    string `json:"org_id"`
	InviteID string `json:"invite_id" gorm:"primaryKey"`
	RoleID   string `json:"role_id" gorm:"primaryKey"`
}

func (InviteRole) TableName() string { return "core.invite_roles" }

// InviteCode lets anyone who has it join the organization with its roles.
type InviteCode struct {
	ID        string     `json:"id" gorm:"primaryKey"`
	OrgID     string     `json:"org_id"`
	Code      string     `json:"code"`
	CreatedBy *string    `json:"created_by"`
	ExpiresAt *time.Time `json:"expires_at"`
	MaxUses   *int       `json:"max_uses"`
	Uses      int        `json:"uses"`
	RevokedAt *time.Time `json:"revoked_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (InviteCode) TableName() string { return "core.invite_codes" }

type InviteCodeRole struct {
	OrgID  string `json:"org_id"`
	CodeID string `json:"code_id" gorm:"primaryKey"`
	RoleID string `json:"role_id" gorm:"primaryKey"`
}

func (InviteCodeRole) TableName() string { return "core.invite_code_roles" }

type InviteCodeRedemption struct {
	CodeID     string    `json:"code_id" gorm:"primaryKey"`
	EntityID   string    `json:"entity_id" gorm:"primaryKey"`
	RedeemedAt time.Time `json:"redeemed_at"`
}

func (InviteCodeRedemption) TableName() string { return "core.invite_code_redemptions" }
