package model

import "time"

type AuthEventKind string

const (
	AuthEventLoginSucceeded AuthEventKind = "login_succeeded"
	AuthEventLoginFailed    AuthEventKind = "login_failed"
	AuthEventRefreshed      AuthEventKind = "refreshed"
	AuthEventSessionRevoked AuthEventKind = "session_revoked"
)

type AuthMethod string

const (
	AuthMethodPassword AuthMethod = "password"
	AuthMethodAPIKey   AuthMethod = "api_key"
)

type RevokeReason string

const (
	RevokeReasonLogout         RevokeReason = "logout"
	RevokeReasonReuse          RevokeReason = "reuse"
	RevokeReasonPasswordChange RevokeReason = "password_change"
	RevokeReasonDisabled       RevokeReason = "disabled"
	RevokeReasonAdmin          RevokeReason = "admin"
)

// AuthEvent is the audit log. Method is set only on login events and Reason
// only on session_revoked.
type AuthEvent struct {
	ID        string        `json:"id" gorm:"primaryKey"`
	EntityID  *string       `json:"entity_id"`
	SessionID *string       `json:"session_id"`
	Event     AuthEventKind `json:"event"`
	Method    *AuthMethod   `json:"method"`
	Reason    *RevokeReason `json:"reason"`
	Email     *string       `json:"email"`
	TokenJTI  *string       `json:"token_jti" gorm:"column:token_jti"`
	IP        string        `json:"ip" gorm:"column:ip"`
	UserAgent string        `json:"user_agent"`
	CreatedAt time.Time     `json:"created_at"`
}

func (AuthEvent) TableName() string { return "auth.auth_events" }
