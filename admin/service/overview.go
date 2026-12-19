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
	Disabled        int64
	ActiveSessions  int64
	Events24h       int64
	FailedLogins24h int64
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
			(SELECT count(*) FROM auth.entities WHERE disabled_at IS NOT NULL) AS disabled,
			(SELECT count(*) FROM auth.sessions WHERE revoked_at IS NULL AND expires_at > now()) AS active_sessions,
			(SELECT count(*) FROM auth.auth_events WHERE created_at > now() - interval '24 hours') AS events24h,
			(SELECT count(*) FROM auth.auth_events
				WHERE event = 'login_failed' AND created_at > now() - interval '24 hours') AS failed_logins24h`).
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
