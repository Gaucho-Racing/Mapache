package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

type Device struct {
	EntityID     string
	OrgID        string
	OrgName      string
	OrgSlug      string
	Kind         string
	Name         string
	HardwareID   *string
	Connections  int64
	Kafka        int64
	Videos       int64
	CreatedBy    *string
	CreatorEmail *string
	DisabledAt   *time.Time
	Vehicles     string
	LastUsedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

const deviceSelect = `
	SELECT d.entity_id, d.org_id, o.name AS org_name, o.slug AS org_slug, d.kind, d.name, d.hardware_id, d.created_by,
		c.email AS creator_email, e.disabled_at, d.created_at, d.updated_at,
		coalesce((SELECT string_agg(v.name, ', ' ORDER BY v.name)
			FROM core.device_vehicles dv JOIN core.vehicles v ON v.id = dv.vehicle_id
			WHERE dv.device_id = d.entity_id), '') AS vehicles,
		(SELECT count(*) FROM core.device_vehicles dv WHERE dv.device_id = d.entity_id) AS connections,
		(SELECT count(*) FROM core.device_vehicles dv WHERE dv.device_id = d.entity_id AND dv.kafka_enabled_at IS NOT NULL) AS kafka,
		(SELECT count(*) FROM media.videos mv WHERE mv.device_id = d.entity_id) AS videos,
		(SELECT max(k.last_used_at) FROM auth.api_keys k WHERE k.entity_id = d.entity_id) AS last_used_at
	FROM core.devices d
	JOIN auth.entities e ON e.id = d.entity_id
	JOIN core.organizations o ON o.id = d.org_id
	LEFT JOIN auth.entities c ON c.id = d.created_by`

// GetDevice returns nil, nil for entities that are not devices.
func GetDevice(ctx context.Context, entityID string) (*Device, error) {
	var rows []Device
	if err := database.DB.WithContext(ctx).Raw(deviceSelect+` WHERE d.entity_id = ?`, entityID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("get device %s: %w", entityID, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func ListOrgDevices(ctx context.Context, orgID string) ([]Device, error) {
	var rows []Device
	err := database.DB.WithContext(ctx).Raw(deviceSelect+` WHERE d.org_id = ? ORDER BY e.disabled_at IS NOT NULL, d.name`, orgID).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list devices of %s: %w", orgID, err)
	}
	return rows, nil
}

var DeviceKinds = []string{"mobile", "tcm", "custom", "wingest"}

type DeviceFilter struct {
	Query  string
	Kind   string
	OrgID  string
	Status string
}

var DeviceStatuses = []string{"enabled", "disabled"}

func ListDevices(ctx context.Context, f DeviceFilter, page int) ([]Device, bool, error) {
	var rows []Device
	err := database.DB.WithContext(ctx).Raw(deviceSelect+`
		WHERE (@kind = '' OR d.kind = @kind)
			AND (@org = '' OR d.org_id = @org)
			AND (@status = '' OR (@status = 'disabled') = (e.disabled_at IS NOT NULL))
			AND (@q = '' OR d.entity_id ILIKE '%' || @q || '%' OR d.name ILIKE '%' || @q || '%'
				OR d.hardware_id ILIKE '%' || @q || '%' OR o.name ILIKE '%' || @q || '%')
		ORDER BY d.created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("q", f.Query), sql.Named("kind", f.Kind), sql.Named("org", f.OrgID), sql.Named("status", f.Status),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list devices: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

type APIKey struct {
	ID          string
	Status      string
	VehicleID   *string
	VehicleName *string
	VehicleSlug *string
	LastUsedAt  *time.Time
	ExpiresAt   *time.Time
	CreatedBy   *string
	CreatedAt   time.Time
	RevokedBy   *string
	RevokedAt   *time.Time
}

func ListAPIKeys(ctx context.Context, entityID string) ([]APIKey, error) {
	var rows []APIKey
	err := database.DB.WithContext(ctx).Raw(`
		SELECT k.id, k.last_used_at, k.expires_at, k.created_by, k.created_at, k.revoked_by, k.revoked_at,
			v.id AS vehicle_id, v.name AS vehicle_name, v.slug AS vehicle_slug,
			CASE
				WHEN k.revoked_at IS NOT NULL THEN 'revoked'
				WHEN k.expires_at <= now() THEN 'expired'
				ELSE 'active'
			END AS status
		FROM auth.api_keys k
		LEFT JOIN core.device_vehicles dv ON dv.api_key_id = k.id
		LEFT JOIN core.vehicles v ON v.id = dv.vehicle_id
		WHERE k.entity_id = ?
		ORDER BY k.revoked_at IS NOT NULL, k.created_at DESC`, entityID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list api keys of %s: %w", entityID, err)
	}
	return rows, nil
}

// RevokeAPIKey leaves revoked_by empty: admin acts outside any entity.
func RevokeAPIKey(ctx context.Context, entityID, keyID string) error {
	res := database.DB.WithContext(ctx).Exec(
		`UPDATE auth.api_keys SET revoked_at = now() WHERE id = ? AND entity_id = ? AND revoked_at IS NULL`, keyID, entityID)
	if res.Error != nil {
		return fmt.Errorf("revoke api key %s: %w", keyID, res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
