package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/model"
)

type Org struct {
	ID             string
	Slug           string
	Name           string
	LogoURL        *string `gorm:"column:logo_url"`
	CreatedBy      *string
	CreatorEmail   *string
	Members        int64
	Roles          int64
	PendingInvites int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const orgSelect = `
	SELECT o.id, o.slug, o.name, o.logo_url, o.created_by, e.email AS creator_email, o.created_at, o.updated_at,
		(SELECT count(*) FROM core.memberships m WHERE m.org_id = o.id) AS members,
		(SELECT count(*) FROM core.roles r WHERE r.org_id = o.id) AS roles,
		(SELECT count(*) FROM core.invites i
			WHERE i.org_id = o.id AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()) AS pending_invites
	FROM core.organizations o
	LEFT JOIN auth.entities e ON e.id = o.created_by`

func ListOrgs(ctx context.Context, search string, page int) ([]Org, bool, error) {
	var rows []Org
	err := database.DB.WithContext(ctx).Raw(orgSelect+`
		WHERE @q = '' OR o.id ILIKE '%' || @q || '%' OR o.slug ILIKE '%' || @q || '%' OR o.name ILIKE '%' || @q || '%'
		ORDER BY o.created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("q", search), sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list organizations: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

func GetOrg(ctx context.Context, orgID string) (*Org, error) {
	var rows []Org
	if err := database.DB.WithContext(ctx).Raw(orgSelect+` WHERE o.id = @id`, sql.Named("id", orgID)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("get organization %s: %w", orgID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

type OrgMember struct {
	EntityID   string
	EntityType string
	Email      string
	FirstName  *string
	LastName   *string
	Roles      string
	JoinedAt   time.Time
}

func ListOrgMembers(ctx context.Context, orgID string) ([]OrgMember, error) {
	var rows []OrgMember
	err := database.DB.WithContext(ctx).Raw(`
		SELECT m.entity_id, m.entity_type, e.email, u.first_name, u.last_name, m.created_at AS joined_at,
			coalesce((SELECT string_agg(r.name, ', ' ORDER BY r.system DESC, r.name)
				FROM core.membership_roles mr JOIN core.roles r ON r.id = mr.role_id
				WHERE mr.org_id = m.org_id AND mr.entity_id = m.entity_id), '') AS roles
		FROM core.memberships m
		JOIN auth.entities e ON e.id = m.entity_id
		LEFT JOIN core.users u ON u.entity_id = m.entity_id
		WHERE m.org_id = ?
		ORDER BY m.created_at`, orgID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list members of %s: %w", orgID, err)
	}
	return rows, nil
}

type OrgRole struct {
	ID          string
	Name        string
	Description string
	System      bool
	Permissions string
	Members     int64
	CreatedAt   time.Time
}

func ListOrgRoles(ctx context.Context, orgID string) ([]OrgRole, error) {
	var rows []OrgRole
	err := database.DB.WithContext(ctx).Raw(`
		SELECT r.id, r.name, r.description, r.system, r.created_at,
			coalesce((SELECT string_agg(p.permission, ', ' ORDER BY p.permission)
				FROM core.role_permissions p WHERE p.role_id = r.id), '') AS permissions,
			(SELECT count(*) FROM core.membership_roles mr WHERE mr.role_id = r.id) AS members
		FROM core.roles r
		WHERE r.org_id = ?
		ORDER BY r.system DESC, r.name`, orgID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list roles of %s: %w", orgID, err)
	}
	return rows, nil
}

type OrgInvite struct {
	ID         string
	Email      string
	Roles      string
	Status     string
	InvitedBy  *string
	AcceptedBy *string
	ExpiresAt  time.Time
	AcceptedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

func ListOrgVehicles(ctx context.Context, orgID string) ([]model.Vehicle, error) {
	var rows []model.Vehicle
	err := database.DB.WithContext(ctx).Where("org_id = ?", orgID).
		Order("archived_at IS NOT NULL, created_at DESC").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list vehicles of %s: %w", orgID, err)
	}
	return rows, nil
}

func ListOrgInvites(ctx context.Context, orgID string) ([]OrgInvite, error) {
	var rows []OrgInvite
	err := database.DB.WithContext(ctx).Raw(`
		SELECT i.id, i.email, i.invited_by, i.accepted_by, i.expires_at, i.accepted_at, i.revoked_at, i.created_at,
			CASE
				WHEN i.accepted_at IS NOT NULL THEN 'accepted'
				WHEN i.revoked_at IS NOT NULL THEN 'revoked'
				WHEN i.declined_at IS NOT NULL THEN 'declined'
				WHEN i.expires_at <= now() THEN 'expired'
				ELSE 'pending'
			END AS status,
			coalesce((SELECT string_agg(r.name, ', ' ORDER BY r.system DESC, r.name)
				FROM core.invite_roles ir JOIN core.roles r ON r.id = ir.role_id
				WHERE ir.invite_id = i.id), '') AS roles
		FROM core.invites i
		WHERE i.org_id = ?
		ORDER BY i.created_at DESC`, orgID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list invites of %s: %w", orgID, err)
	}
	return rows, nil
}

type OrgInviteCode struct {
	ID        string
	Code      string
	Roles     string
	Status    string
	CreatedBy *string
	Uses      int
	MaxUses   *int
	ExpiresAt *time.Time
	CreatedAt time.Time
}

func ListOrgInviteCodes(ctx context.Context, orgID string) ([]OrgInviteCode, error) {
	var rows []OrgInviteCode
	err := database.DB.WithContext(ctx).Raw(`
		SELECT c.id, c.code, c.created_by, c.uses, c.max_uses, c.expires_at, c.created_at,
			CASE
				WHEN c.revoked_at IS NOT NULL THEN 'revoked'
				WHEN c.expires_at <= now() THEN 'expired'
				WHEN c.uses >= c.max_uses THEN 'used up'
				ELSE 'active'
			END AS status,
			coalesce((SELECT string_agg(r.name, ', ' ORDER BY r.system DESC, r.name)
				FROM core.invite_code_roles cr JOIN core.roles r ON r.id = cr.role_id
				WHERE cr.code_id = c.id), '') AS roles
		FROM core.invite_codes c
		WHERE c.org_id = ?
		ORDER BY c.created_at DESC`, orgID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list invite codes of %s: %w", orgID, err)
	}
	return rows, nil
}

type EntityOrg struct {
	OrgID    string
	Name     string
	Slug     string
	Roles    string
	JoinedAt time.Time
}

func ListEntityOrgs(ctx context.Context, entityID string) ([]EntityOrg, error) {
	var rows []EntityOrg
	err := database.DB.WithContext(ctx).Raw(`
		SELECT o.id AS org_id, o.name, o.slug, m.created_at AS joined_at,
			coalesce((SELECT string_agg(r.name, ', ' ORDER BY r.system DESC, r.name)
				FROM core.membership_roles mr JOIN core.roles r ON r.id = mr.role_id
				WHERE mr.org_id = m.org_id AND mr.entity_id = m.entity_id), '') AS roles
		FROM core.memberships m
		JOIN core.organizations o ON o.id = m.org_id
		WHERE m.entity_id = ?
		ORDER BY o.name`, entityID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list organizations of %s: %w", entityID, err)
	}
	return rows, nil
}
