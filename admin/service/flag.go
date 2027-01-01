package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/flag"
	"gorm.io/gorm"
)

var ErrInvalidFlagTarget = errors.New("enter an email address, or an organization ID or slug")

type FlagTarget struct {
	Email   *string
	OrgID   *string
	OrgName *string
	OrgSlug *string
	AddedAt time.Time
}

type FlagView struct {
	flag.Definition
	Everyone  bool
	UpdatedAt *time.Time
	Targets   []FlagTarget
}

// ListFlags returns every flag in the catalog with who it is on for.
func ListFlags(ctx context.Context) ([]FlagView, error) {
	var rows []struct {
		Key       string
		Everyone  bool
		UpdatedAt time.Time
	}
	if err := database.DB.WithContext(ctx).Raw(`SELECT key, everyone, updated_at FROM core.feature_flags`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list feature flags: %w", err)
	}
	var targets []struct {
		FlagKey string
		FlagTarget
	}
	err := database.DB.WithContext(ctx).Raw(`
		SELECT t.flag_key, t.email, t.org_id, o.name AS org_name, o.slug AS org_slug, t.added_at
		FROM core.feature_flag_targets t
		LEFT JOIN core.organizations o ON o.id = t.org_id
		ORDER BY t.email NULLS LAST, o.name`).Scan(&targets).Error
	if err != nil {
		return nil, fmt.Errorf("list feature flag targets: %w", err)
	}
	out := make([]FlagView, len(flag.Catalog))
	for i, d := range flag.Catalog {
		out[i] = FlagView{Definition: d}
		for _, r := range rows {
			if r.Key == string(d.Key) {
				out[i].Everyone, out[i].UpdatedAt = r.Everyone, &r.UpdatedAt
			}
		}
		for _, t := range targets {
			if t.FlagKey == string(d.Key) {
				out[i].Targets = append(out[i].Targets, t.FlagTarget)
			}
		}
	}
	return out, nil
}

func SetFlagEveryone(ctx context.Context, key string, on bool) error {
	if _, ok := flag.Lookup(key); !ok {
		return ErrNotFound
	}
	return database.DB.WithContext(ctx).Exec(`
		INSERT INTO core.feature_flags (key, everyone) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET everyone = excluded.everyone, updated_at = now()`, key, on).Error
}

// AddFlagTarget turns a flag on for an email, or for an organization given
// by ID or slug, and returns what it was turned on for.
func AddFlagTarget(ctx context.Context, key, target string) (string, error) {
	if _, ok := flag.Lookup(key); !ok {
		return "", ErrNotFound
	}
	target = strings.TrimSpace(target)
	var email, orgID *string
	switch {
	case target == "":
		return "", ErrInvalidFlagTarget
	case strings.Contains(target, "@"):
		email = &target
	default:
		id, err := ResolveOrg(ctx, target)
		if errors.Is(err, ErrNotFound) {
			return "", ErrInvalidFlagTarget
		}
		if err != nil {
			return "", err
		}
		orgID = &id
	}
	err := database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`
			INSERT INTO core.feature_flags (key) VALUES (?)
			ON CONFLICT (key) DO UPDATE SET updated_at = now()`, key).Error; err != nil {
			return err
		}
		return tx.Exec(`
			INSERT INTO core.feature_flag_targets (flag_key, email, org_id) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`, key, email, orgID).Error
	})
	if err != nil {
		return "", fmt.Errorf("add feature flag target: %w", err)
	}
	if email != nil {
		return *email, nil
	}
	return *orgID, nil
}

func RemoveFlagTarget(ctx context.Context, key, email, orgID string) error {
	return database.DB.WithContext(ctx).Exec(`
		DELETE FROM core.feature_flag_targets
		WHERE flag_key = ? AND (email = NULLIF(?, '')::citext OR org_id = NULLIF(?, ''))`, key, email, orgID).Error
}
