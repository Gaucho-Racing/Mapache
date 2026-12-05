package service

import (
	"fmt"
	"slices"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

type RoleRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	System bool   `json:"system"`
}

type MemberView struct {
	EntityID   string           `json:"entity_id"`
	EntityType model.EntityType `json:"entity_type"`
	Email      string           `json:"email"`
	FirstName  *string          `json:"first_name"`
	LastName   *string          `json:"last_name"`
	AvatarURL  *string          `json:"avatar_url"`
	Roles      []RoleRef        `json:"roles"`
	JoinedAt   time.Time        `json:"joined_at"`
}

type PermissionsView struct {
	Owner       bool     `json:"owner"`
	Permissions []string `json:"permissions"`
}

func ListMembers(actor Actor, orgID string) ([]MemberView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return listMembers(database.DB, orgID, "")
}

func MyPermissions(actor Actor, orgID string) (*PermissionsView, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	return &PermissionsView{Owner: access.Owner, Permissions: access.Permissions()}, nil
}

// SetMemberRoles replaces a member's roles. The actor must be able to grant
// every role being added or taken away.
func SetMemberRoles(actor Actor, orgID, entityID string, roleIDs []string) (*MemberView, error) {
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockOrg(tx, orgID); err != nil {
			return err
		}
		access, err := requirePermission(tx, orgID, actor, permission.MembersManage)
		if err != nil {
			return err
		}
		if _, err := memberType(tx, orgID, entityID); err != nil {
			return err
		}
		roles, err := listRoles(tx, orgID, nil)
		if err != nil {
			return err
		}
		byID := map[string]RoleView{}
		for _, r := range roles {
			byID[r.ID] = r
		}
		wanted := []string{}
		for _, id := range roleIDs {
			if _, ok := byID[id]; !ok {
				return invalid("unknown role %q", id)
			}
			if !slices.Contains(wanted, id) {
				wanted = append(wanted, id)
			}
		}
		var current []string
		if err := tx.Raw(`SELECT role_id FROM core.membership_roles WHERE org_id = ? AND entity_id = ?`, orgID, entityID).
			Scan(&current).Error; err != nil {
			return fmt.Errorf("load member roles: %w", err)
		}
		for _, id := range symmetricDifference(current, wanted) {
			if r := byID[id]; !access.canGrant(r.System, r.Permissions) {
				return ErrForbidden
			}
		}
		if err := tx.Exec(`DELETE FROM core.membership_roles WHERE org_id = ? AND entity_id = ?`, orgID, entityID).Error; err != nil {
			return fmt.Errorf("clear member roles: %w", err)
		}
		if err := assignRoles(tx, orgID, entityID, wanted); err != nil {
			return err
		}
		return ensureOwnerRemains(tx, orgID)
	})
	if err != nil {
		return nil, err
	}
	members, err := listMembers(database.DB, orgID, entityID)
	if err != nil {
		return nil, err
	}
	return &members[0], nil
}

// RemoveMember lets anyone leave, and lets holders of members.manage remove
// members whose roles they could have granted.
func RemoveMember(actor Actor, orgID, entityID string) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockOrg(tx, orgID); err != nil {
			return err
		}
		if entityID == actor.ID {
			if _, err := loadAccess(tx, orgID, actor.ID); err != nil {
				return err
			}
		} else {
			access, err := requirePermission(tx, orgID, actor, permission.MembersManage)
			if err != nil {
				return err
			}
			if _, err := memberType(tx, orgID, entityID); err != nil {
				return err
			}
			target, err := loadAccess(tx, orgID, entityID)
			if err != nil {
				return err
			}
			if !access.canGrant(target.Owner, target.Permissions()) {
				return ErrForbidden
			}
		}
		if err := tx.Exec(`DELETE FROM core.memberships WHERE org_id = ? AND entity_id = ?`, orgID, entityID).Error; err != nil {
			return fmt.Errorf("remove member: %w", err)
		}
		return ensureOwnerRemains(tx, orgID)
	})
}

func memberType(tx *gorm.DB, orgID, entityID string) (model.EntityType, error) {
	var t model.EntityType
	if err := tx.Raw(`SELECT entity_type FROM core.memberships WHERE org_id = ? AND entity_id = ?`, orgID, entityID).
		Scan(&t).Error; err != nil {
		return "", fmt.Errorf("look up member: %w", err)
	}
	if t == "" {
		return "", ErrNotFound
	}
	return t, nil
}

func assignRoles(tx *gorm.DB, orgID, entityID string, roleIDs []string) error {
	if len(roleIDs) == 0 {
		return nil
	}
	rows := make([]model.MembershipRole, len(roleIDs))
	for i, r := range roleIDs {
		rows[i] = model.MembershipRole{OrgID: orgID, EntityID: entityID, RoleID: r}
	}
	if err := tx.Create(&rows).Error; err != nil {
		return fmt.Errorf("assign roles: %w", err)
	}
	return nil
}

// listMembers reads emails from auth.entities: core references entities but
// never writes them.
func listMembers(db *gorm.DB, orgID, entityID string) ([]MemberView, error) {
	query := `
		SELECT m.entity_id, m.entity_type, e.email, u.first_name, u.last_name, u.avatar_url, m.created_at AS joined_at
		FROM core.memberships m
		JOIN auth.entities e ON e.id = m.entity_id
		LEFT JOIN core.users u ON u.entity_id = m.entity_id
		WHERE m.org_id = @org AND (CAST(@entity AS text) = '' OR m.entity_id = @entity)
		ORDER BY m.created_at, m.entity_id`
	args := map[string]any{"org": orgID, "entity": entityID}
	var rows []struct {
		EntityID   string
		EntityType model.EntityType
		Email      string
		FirstName  *string
		LastName   *string
		AvatarURL  *string `gorm:"column:avatar_url"`
		JoinedAt   time.Time
	}
	if err := db.Raw(query, args).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	members := make([]MemberView, len(rows))
	for i, r := range rows {
		members[i] = MemberView{EntityID: r.EntityID, EntityType: r.EntityType, Email: r.Email, FirstName: r.FirstName,
			LastName: r.LastName, AvatarURL: r.AvatarURL, JoinedAt: r.JoinedAt}
	}
	if len(members) == 0 {
		if entityID != "" {
			return nil, ErrNotFound
		}
		return []MemberView{}, nil
	}
	var roles []struct {
		EntityID string
		ID       string
		Name     string
		System   bool
	}
	if err := db.Raw(`
		SELECT mr.entity_id, r.id, r.name, r.system
		FROM core.membership_roles mr
		JOIN core.roles r ON r.id = mr.role_id
		WHERE mr.org_id = @org AND (CAST(@entity AS text) = '' OR mr.entity_id = @entity)
		ORDER BY r.system DESC, r.name`, args).Scan(&roles).Error; err != nil {
		return nil, fmt.Errorf("list member roles: %w", err)
	}
	byEntity := map[string][]RoleRef{}
	for _, r := range roles {
		byEntity[r.EntityID] = append(byEntity[r.EntityID], RoleRef{ID: r.ID, Name: r.Name, System: r.System})
	}
	for i := range members {
		members[i].Roles = byEntity[members[i].EntityID]
		if members[i].Roles == nil {
			members[i].Roles = []RoleRef{}
		}
	}
	return members, nil
}

func symmetricDifference(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			out = append(out, x)
		}
	}
	return out
}
