package model

import "time"

type Admin struct {
	Email     string    `json:"email" gorm:"primaryKey"`
	AddedBy   string    `json:"added_by"`
	CreatedAt time.Time `json:"created_at"`
}

func (Admin) TableName() string { return "admin.admins" }

type AdminAction string

const (
	AdminActionSignIn         AdminAction = "sign_in"
	AdminActionAddAdmin       AdminAction = "admin.add"
	AdminActionRemoveAdmin    AdminAction = "admin.remove"
	AdminActionDisableEntity  AdminAction = "entity.disable"
	AdminActionEnableEntity   AdminAction = "entity.enable"
	AdminActionRevokeAPIKey   AdminAction = "api_key.revoke"
	AdminActionRevokeSession  AdminAction = "session.revoke"
	AdminActionSetRateLimit   AdminAction = "rate_limit.set"
	AdminActionResetRateLimit AdminAction = "rate_limit.reset"
	AdminActionRunMigration   AdminAction = "migration.run"
)

// AdminAuditEvent records who did what in admin. Target names what the
// action touched, such as an entity ID or "postgres up_to 10".
type AdminAuditEvent struct {
	ID        string      `json:"id" gorm:"primaryKey"`
	Actor     string      `json:"actor"`
	Action    AdminAction `json:"action"`
	Target    string      `json:"target"`
	IP        string      `json:"ip" gorm:"column:ip"`
	UserAgent string      `json:"user_agent"`
	CreatedAt time.Time   `json:"created_at"`
}

func (AdminAuditEvent) TableName() string { return "admin.audit_events" }
