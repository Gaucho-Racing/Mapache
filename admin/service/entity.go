package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

type Entity struct {
	ID                string
	Type              string
	Email             string
	EmailVerifiedAt   *time.Time
	DisabledAt        *time.Time
	CreatedAt         time.Time
	PasswordUpdatedAt *time.Time
	ActiveSessions    int64
	LastLoginAt       *time.Time
	FirstName         *string
	LastName          *string
	AvatarURL         *string `gorm:"column:avatar_url"`
	ProfileUpdatedAt  *time.Time
	Orgs              int64
	DeviceName        *string
	DeviceKind        *string
	ActiveKeys        int64
}

var EntityTypes = []string{"user", "service_account", "device"}

type EntityFilter struct {
	Query string
	Type  string
}

const entitySelect = `
	SELECT e.id, e.type, e.email, e.email_verified_at, e.disabled_at, e.created_at,
		p.updated_at AS password_updated_at,
		u.first_name, u.last_name, u.avatar_url, u.updated_at AS profile_updated_at,
		d.name AS device_name, d.kind AS device_kind,
		(SELECT count(*) FROM core.memberships m WHERE m.entity_id = e.id) + (d.org_id IS NOT NULL)::int AS orgs,
		(SELECT count(*) FROM auth.api_keys k
			WHERE k.entity_id = e.id AND k.revoked_at IS NULL AND (k.expires_at IS NULL OR k.expires_at > now())) AS active_keys,
		(SELECT count(*) FROM auth.sessions s
			WHERE s.entity_id = e.id AND s.revoked_at IS NULL AND s.expires_at > now()) AS active_sessions,
		(SELECT max(a.created_at) FROM auth.auth_events a
			WHERE a.entity_id = e.id AND a.event = 'login_succeeded') AS last_login_at
	FROM auth.entities e
	LEFT JOIN auth.password_credentials p ON p.entity_id = e.id
	LEFT JOIN core.users u ON u.entity_id = e.id
	LEFT JOIN core.devices d ON d.entity_id = e.id`

func ListEntities(ctx context.Context, f EntityFilter, page int) ([]Entity, bool, error) {
	var rows []Entity
	err := database.DB.WithContext(ctx).Raw(entitySelect+`
		WHERE (@type = '' OR e.type = @type)
			AND (@q = '' OR e.id ILIKE '%' || @q || '%' OR e.email ILIKE '%' || @q || '%'
				OR (u.first_name || ' ' || u.last_name) ILIKE '%' || @q || '%' OR d.name ILIKE '%' || @q || '%')
		ORDER BY e.created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("q", f.Query), sql.Named("type", f.Type), sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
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

// SetDisabled also revokes the entity's sessions when disabling, so none
// outlives the change by more than an access token's lifetime.
func SetDisabled(ctx context.Context, entityID string, disabled bool, ip, userAgent string) error {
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
		return revokeSessions(tx, "entity_id = ?", entityID, model.RevokeReasonDisabled, ip, userAgent)
	})
}
