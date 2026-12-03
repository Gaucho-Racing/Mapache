package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

var SessionStatuses = []string{"active", "rotated", "revoked", "expired"}

type RefreshToken struct {
	ID        string
	EntityID  string
	Email     *string
	FamilyID  string
	Status    string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	RevokedAt *time.Time
}

type TokenFilter struct {
	EntityID string
	FamilyID string
	Status   string
}

func ListRefreshTokens(ctx context.Context, f TokenFilter, page int) ([]RefreshToken, bool, error) {
	var rows []RefreshToken
	err := database.DB.WithContext(ctx).Raw(`
		SELECT * FROM (
			SELECT r.id, r.entity_id, p.email, r.family_id, r.created_at, r.expires_at, r.used_at, r.revoked_at,
				CASE
					WHEN r.revoked_at IS NOT NULL THEN 'revoked'
					WHEN r.used_at IS NOT NULL THEN 'rotated'
					WHEN r.expires_at <= now() THEN 'expired'
					ELSE 'active'
				END AS status
			FROM auth.refresh_tokens r
			LEFT JOIN auth.password_credentials p ON p.entity_id = r.entity_id
		) t
		WHERE (@entity = '' OR entity_id = @entity)
			AND (@family = '' OR family_id = @family)
			AND (@status = '' OR status = @status)
		ORDER BY created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("entity", f.EntityID), sql.Named("family", f.FamilyID), sql.Named("status", f.Status),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list refresh tokens: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

// SessionFamily is one login: every refresh token rotated from it.
type SessionFamily struct {
	FamilyID      string
	Tokens        int64
	StartedAt     time.Time
	LastRotatedAt time.Time
	ExpiresAt     time.Time
	Status        string
}

func ListSessionFamilies(ctx context.Context, entityID string) ([]SessionFamily, error) {
	var rows []SessionFamily
	err := database.DB.WithContext(ctx).Raw(`
		SELECT family_id, count(*) AS tokens,
			min(created_at) AS started_at, max(created_at) AS last_rotated_at, max(expires_at) AS expires_at,
			CASE
				WHEN bool_or(used_at IS NULL AND revoked_at IS NULL AND expires_at > now()) THEN 'active'
				WHEN bool_or(revoked_at IS NOT NULL) THEN 'revoked'
				ELSE 'expired'
			END AS status
		FROM auth.refresh_tokens
		WHERE entity_id = ?
		GROUP BY family_id
		ORDER BY max(created_at) DESC`, entityID).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list session families for %s: %w", entityID, err)
	}
	return rows, nil
}

func RevokeFamily(ctx context.Context, familyID string) error {
	err := database.DB.WithContext(ctx).
		Exec(`UPDATE auth.refresh_tokens SET revoked_at = now() WHERE family_id = ? AND revoked_at IS NULL`, familyID).Error
	if err != nil {
		return fmt.Errorf("revoke family %s: %w", familyID, err)
	}
	return nil
}
