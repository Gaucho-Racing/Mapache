package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
	"gorm.io/gorm"
)

var ErrInvalidRateLimit = ratelimit.ErrInvalidValue

type OrgRateLimit struct {
	Limit     ratelimit.Limit
	Override  *ratelimit.Value
	Effective ratelimit.Value
	UpdatedAt *time.Time
}

func ListOrgRateLimits(ctx context.Context, orgID string) ([]OrgRateLimit, error) {
	var rows []model.OrgRateLimit
	if err := database.DB.WithContext(ctx).Where("org_id = ?", orgID).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list rate limits of %s: %w", orgID, err)
	}
	byKey := make(map[string]model.OrgRateLimit, len(rows))
	for _, r := range rows {
		byKey[r.LimitKey] = r
	}
	out := make([]OrgRateLimit, len(ratelimit.Catalog))
	for i, l := range ratelimit.Catalog {
		out[i] = OrgRateLimit{Limit: l, Effective: l.Default}
		if r, ok := byKey[l.Key]; ok {
			v := valueOf(r)
			out[i].Override, out[i].Effective, out[i].UpdatedAt = &v, v, &r.UpdatedAt
		}
	}
	return out, nil
}

func SetOrgRateLimit(ctx context.Context, orgID, key string, v ratelimit.Value) error {
	l, ok := ratelimit.Lookup(key)
	if !ok {
		return ErrNotFound
	}
	if err := l.Validate(v); err != nil {
		return err
	}
	var perMinute *int64
	if l.Kind == ratelimit.KindRate {
		perMinute = &v.PerMinute
	}
	err := database.DB.WithContext(ctx).Exec(`
		INSERT INTO core.org_rate_limits (org_id, limit_key, per_minute, burst)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (org_id, limit_key) DO UPDATE
		SET per_minute = excluded.per_minute, burst = excluded.burst, updated_at = now()`,
		orgID, key, perMinute, v.Burst).Error
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("set rate limit %s of %s: %w", key, orgID, err)
	}
	return nil
}

func ResetOrgRateLimit(ctx context.Context, orgID, key string) error {
	err := database.DB.WithContext(ctx).Exec(`DELETE FROM core.org_rate_limits WHERE org_id = ? AND limit_key = ?`, orgID, key).Error
	if err != nil {
		return fmt.Errorf("reset rate limit %s of %s: %w", key, orgID, err)
	}
	return nil
}

type RateLimitOverride struct {
	OrgID     string
	OrgName   string
	Limit     ratelimit.Limit
	Value     ratelimit.Value
	UpdatedAt time.Time
}

func ListRateLimitOverrides(ctx context.Context) ([]RateLimitOverride, error) {
	var rows []struct {
		model.OrgRateLimit
		OrgName string
	}
	err := database.DB.WithContext(ctx).Raw(`
		SELECT l.*, o.name AS org_name
		FROM core.org_rate_limits l
		JOIN core.organizations o ON o.id = l.org_id
		ORDER BY o.name, l.limit_key`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list rate limit overrides: %w", err)
	}
	out := make([]RateLimitOverride, 0, len(rows))
	for _, r := range rows {
		l, ok := ratelimit.Lookup(r.LimitKey)
		if !ok {
			l = ratelimit.Limit{Key: r.LimitKey, Name: r.LimitKey}
		}
		out = append(out, RateLimitOverride{OrgID: r.OrgID, OrgName: r.OrgName, Limit: l, Value: valueOf(r.OrgRateLimit), UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func valueOf(r model.OrgRateLimit) ratelimit.Value {
	v := ratelimit.Value{Burst: r.Burst}
	if r.PerMinute != nil {
		v.PerMinute = *r.PerMinute
	}
	return v
}

func ResolveOrg(ctx context.Context, idOrSlug string) (string, error) {
	var ids []string
	err := database.DB.WithContext(ctx).Raw(`SELECT id FROM core.organizations WHERE id = ? OR slug = ?`, idOrSlug, idOrSlug).Scan(&ids).Error
	if err != nil {
		return "", fmt.Errorf("resolve organization %q: %w", idOrSlug, err)
	}
	if len(ids) != 1 {
		return "", ErrNotFound
	}
	return ids[0], nil
}

type OrgChoice struct {
	ID   string
	Slug string
	Name string
}

func ListOrgChoices(ctx context.Context) ([]OrgChoice, error) {
	var rows []OrgChoice
	if err := database.DB.WithContext(ctx).Raw(`SELECT id, slug, name FROM core.organizations ORDER BY name LIMIT 500`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}
	return rows, nil
}
