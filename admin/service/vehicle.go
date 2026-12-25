package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

type Vehicle struct {
	ID          string
	OrgID       string
	OrgName     string
	OrgSlug     string
	Slug        string
	Name        string
	Description string
	ArchivedAt  *time.Time
	ArchivedBy  *string
	CreatedBy   *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Devices     int64
	Videos      int64
}

var VehicleStatuses = []string{"active", "archived"}

type VehicleFilter struct {
	Query  string
	OrgID  string
	Status string
}

const vehicleSelect = `
	SELECT v.id, v.org_id, o.name AS org_name, o.slug AS org_slug, v.slug, v.name, v.description,
		v.archived_at, v.archived_by, v.created_by, v.created_at, v.updated_at,
		(SELECT count(*) FROM core.device_vehicles dv WHERE dv.vehicle_id = v.id) AS devices,
		(SELECT count(*) FROM media.videos mv WHERE mv.vehicle_id = v.id) AS videos
	FROM core.vehicles v
	JOIN core.organizations o ON o.id = v.org_id`

func ListVehicles(ctx context.Context, f VehicleFilter, page int) ([]Vehicle, bool, error) {
	var rows []Vehicle
	err := database.DB.WithContext(ctx).Raw(vehicleSelect+`
		WHERE (@org = '' OR v.org_id = @org)
			AND (@status = '' OR (@status = 'archived') = (v.archived_at IS NOT NULL))
			AND (@q = '' OR v.id ILIKE '%' || @q || '%' OR v.slug ILIKE '%' || @q || '%' OR v.name ILIKE '%' || @q || '%'
				OR o.name ILIKE '%' || @q || '%')
		ORDER BY v.archived_at IS NOT NULL, v.created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("q", f.Query), sql.Named("org", f.OrgID), sql.Named("status", f.Status),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list vehicles: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

func GetVehicle(ctx context.Context, vehicleID string) (*Vehicle, error) {
	var rows []Vehicle
	if err := database.DB.WithContext(ctx).Raw(vehicleSelect+` WHERE v.id = @id`, sql.Named("id", vehicleID)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("get vehicle %s: %w", vehicleID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// Connection is one device connected to one vehicle through its own key.
type Connection struct {
	DeviceID       string
	DeviceName     string
	DeviceKind     string
	DeviceDisabled bool
	VehicleID      string
	VehicleName    string
	VehicleSlug    string
	APIKeyID       string
	KeyStatus      string
	KeyLastUsedAt  *time.Time
	KafkaEnabledAt *time.Time
	CreatedBy      *string
	CreatedAt      time.Time
}

const connectionSelect = `
	SELECT dv.device_id, d.name AS device_name, d.kind AS device_kind, e.disabled_at IS NOT NULL AS device_disabled,
		dv.vehicle_id, v.name AS vehicle_name, v.slug AS vehicle_slug, dv.api_key_id, k.last_used_at AS key_last_used_at,
		dv.kafka_enabled_at, dv.created_by, dv.created_at,
		CASE
			WHEN k.revoked_at IS NOT NULL THEN 'revoked'
			WHEN k.expires_at <= now() THEN 'expired'
			ELSE 'active'
		END AS key_status
	FROM core.device_vehicles dv
	JOIN core.devices d ON d.entity_id = dv.device_id
	JOIN auth.entities e ON e.id = dv.device_id
	JOIN core.vehicles v ON v.id = dv.vehicle_id
	JOIN auth.api_keys k ON k.id = dv.api_key_id`

func ListVehicleConnections(ctx context.Context, vehicleID string) ([]Connection, error) {
	var rows []Connection
	err := database.DB.WithContext(ctx).Raw(connectionSelect+` WHERE dv.vehicle_id = ? ORDER BY d.name`, vehicleID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list connections of %s: %w", vehicleID, err)
	}
	return rows, nil
}

func ListDeviceConnections(ctx context.Context, deviceID string) ([]Connection, error) {
	var rows []Connection
	err := database.DB.WithContext(ctx).Raw(connectionSelect+` WHERE dv.device_id = ? ORDER BY v.name`, deviceID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list connections of %s: %w", deviceID, err)
	}
	return rows, nil
}

// Labels names the organizations, vehicles and devices behind IDs that only
// ClickHouse rows carry.
func Labels(ctx context.Context, ids []string) (map[string]string, error) {
	labels := map[string]string{}
	if len(ids) == 0 {
		return labels, nil
	}
	var rows []struct {
		ID   string
		Name string
	}
	err := database.DB.WithContext(ctx).Raw(`
		SELECT id, name FROM core.organizations WHERE id IN @ids
		UNION ALL SELECT id, name FROM core.vehicles WHERE id IN @ids
		UNION ALL SELECT entity_id AS id, name::text FROM core.devices WHERE entity_id IN @ids`,
		sql.Named("ids", ids)).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("look up names: %w", err)
	}
	for _, r := range rows {
		labels[r.ID] = r.Name
	}
	return labels, nil
}
