package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"gorm.io/gorm"
)

type Entity struct {
	ID                string
	Type              string
	Email             *string
	DisabledAt        *time.Time
	CreatedAt         time.Time
	PasswordUpdatedAt *time.Time
	ActiveSessions    int64
	LastLoginAt       *time.Time
}

const entitySelect = `
	SELECT e.id, e.type, p.email, e.disabled_at, e.created_at,
		p.updated_at AS password_updated_at,
		(SELECT count(*) FROM auth.refresh_tokens r
			WHERE r.entity_id = e.id AND r.used_at IS NULL AND r.revoked_at IS NULL AND r.expires_at > now()) AS active_sessions,
		(SELECT max(a.created_at) FROM auth.auth_events a
			WHERE a.entity_id = e.id AND a.event = 'login_succeeded') AS last_login_at
	FROM auth.entities e
	LEFT JOIN auth.password_credentials p ON p.entity_id = e.id`

func ListEntities(ctx context.Context, search string, page int) ([]Entity, bool, error) {
	var rows []Entity
	err := database.DB.WithContext(ctx).Raw(entitySelect+`
		WHERE @q = '' OR e.id ILIKE '%' || @q || '%' OR p.email ILIKE '%' || @q || '%'
		ORDER BY e.created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("q", search), sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list entities: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

func GetEntity(ctx context.Context, entityID string) (*Entity, error) {
	var rows []Entity
	err := database.DB.WithContext(ctx).Raw(entitySelect+` WHERE e.id = @id`, sql.Named("id", entityID)).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("get entity %s: %w", entityID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// SetDisabled also revokes the entity's refresh tokens when disabling, so no
// session outlives the change by more than an access token's lifetime.
func SetDisabled(ctx context.Context, entityID string, disabled bool) error {
	return database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var disabledAt any
		if disabled {
			disabledAt = gorm.Expr("now()")
		}
		res := tx.Exec(`UPDATE auth.entities SET disabled_at = ? WHERE id = ?`, disabledAt, entityID)
		if res.Error != nil {
			return fmt.Errorf("update entity %s: %w", entityID, res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if !disabled {
			return nil
		}
		err := tx.Exec(`UPDATE auth.refresh_tokens SET revoked_at = now() WHERE entity_id = ? AND revoked_at IS NULL`, entityID).Error
		if err != nil {
			return fmt.Errorf("revoke sessions for %s: %w", entityID, err)
		}
		return nil
	})
}
