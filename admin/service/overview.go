package service

import (
	"context"
	"fmt"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
)

type Overview struct {
	Users           int64
	ServiceAccounts int64
	Devices         int64
	Organizations   int64
	Vehicles        int64
	CANDatabases    int64
	CANBuses        int64
	Unverified      int64
	Videos          int64
	Recording       int64
	VideoBytes      int64
	PendingSegments int64
	Disabled        int64
	ActiveSessions  int64
	Events24h       int64
	FailedLogins24h int64
	DeadJobs        int64
	SchemaVersion   int64
}

func GetOverview(ctx context.Context) (*Overview, error) {
	var o Overview
	err := database.DB.WithContext(ctx).Raw(`
		SELECT
			(SELECT count(*) FROM auth.entities WHERE type = 'user') AS users,
			(SELECT count(*) FROM auth.entities WHERE type = 'service_account') AS service_accounts,
			(SELECT count(*) FROM auth.entities WHERE type = 'device') AS devices,
			(SELECT count(*) FROM core.organizations) AS organizations,
			(SELECT count(*) FROM core.vehicles WHERE archived_at IS NULL) AS vehicles,
			(SELECT count(*) FROM core.can_databases) AS can_databases,
			(SELECT count(*) FROM core.vehicle_can_buses) AS can_buses,
			(SELECT count(*) FROM auth.entities WHERE type = 'user' AND email_verified_at IS NULL) AS unverified,
			(SELECT count(*) FROM media.videos) AS videos,
			(SELECT count(*) FROM media.videos WHERE ended_at IS NULL) AS recording,
			(SELECT coalesce(sum(size_bytes), 0) FROM media.video_segments WHERE uploaded_at IS NOT NULL)
				+ (SELECT coalesce(sum(init_size), 0) FROM media.videos WHERE init_uploaded_at IS NOT NULL) AS video_bytes,
			(SELECT count(*) FROM media.video_segments WHERE uploaded_at IS NULL) AS pending_segments,
			(SELECT count(*) FROM auth.entities WHERE disabled_at IS NOT NULL) AS disabled,
			(SELECT count(*) FROM auth.sessions WHERE revoked_at IS NULL AND expires_at > now()) AS active_sessions,
			(SELECT count(*) FROM auth.auth_events WHERE created_at > now() - interval '24 hours') AS events24h,
			(SELECT count(*) FROM auth.auth_events
				WHERE event = 'login_failed' AND created_at > now() - interval '24 hours') AS failed_logins24h,
			(SELECT count(*) FROM jobs.runs
				WHERE status = 'dead' AND requeued_at IS NULL AND discarded_at IS NULL) AS dead_jobs`).
		Scan(&o).Error
	if err != nil {
		return nil, fmt.Errorf("load overview: %w", err)
	}
	sqlDB, err := database.DB.DB()
	if err != nil {
		return nil, err
	}
	if o.SchemaVersion, err = dbversion.Current(ctx, sqlDB); err != nil {
		return nil, fmt.Errorf("load schema version: %w", err)
	}
	return &o, nil
}
