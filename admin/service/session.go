package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

var SessionStatuses = []string{"active", "revoked", "expired"}

type Session struct {
	ID         string
	EntityID   string
	Email      *string
	IP         string
	UserAgent  string
	Status     string
	Tokens     int64
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

type SessionFilter struct {
	EntityID string
	Status   string
}

const sessionSelect = `
	SELECT * FROM (
		SELECT s.id, s.entity_id, p.email, s.ip, s.user_agent, s.created_at, s.last_seen_at, s.expires_at, s.revoked_at,
			(SELECT count(*) FROM auth.refresh_tokens r WHERE r.session_id = s.id) AS tokens,
			CASE
				WHEN s.revoked_at IS NOT NULL THEN 'revoked'
				WHEN s.expires_at <= now() THEN 'expired'
				ELSE 'active'
			END AS status
		FROM auth.sessions s
		LEFT JOIN auth.password_credentials p ON p.entity_id = s.entity_id
	) t`

func ListSessions(ctx context.Context, f SessionFilter, page int) ([]Session, bool, error) {
	var rows []Session
	err := database.DB.WithContext(ctx).Raw(sessionSelect+`
		WHERE (@entity = '' OR entity_id = @entity) AND (@status = '' OR status = @status)
		ORDER BY created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("entity", f.EntityID), sql.Named("status", f.Status),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list sessions: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

func GetSession(ctx context.Context, sessionID string) (*Session, error) {
	var rows []Session
	err := database.DB.WithContext(ctx).Raw(sessionSelect+` WHERE id = ?`, sessionID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("get session %s: %w", sessionID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

type RefreshToken struct {
	ID        string
	CreatedAt time.Time
	UsedAt    *time.Time
}

func ListRefreshTokens(ctx context.Context, sessionID string) ([]RefreshToken, error) {
	var rows []RefreshToken
	err := database.DB.WithContext(ctx).
		Raw(`SELECT id, created_at, used_at FROM auth.refresh_tokens WHERE session_id = ? ORDER BY created_at DESC`, sessionID).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list refresh tokens for %s: %w", sessionID, err)
	}
	return rows, nil
}

func RevokeSession(ctx context.Context, sessionID string) error {
	res := database.DB.WithContext(ctx).
		Exec(`UPDATE auth.sessions SET revoked_at = now() WHERE id = ? AND revoked_at IS NULL`, sessionID)
	if res.Error != nil {
		return fmt.Errorf("revoke session %s: %w", sessionID, res.Error)
	}
	return nil
}
