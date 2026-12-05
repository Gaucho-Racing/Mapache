package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

type RoleView struct {
	model.Role
	Permissions []string `json:"permissions"`
	Members     int      `json:"members"`
}

type RoleInput struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Permissions *[]string `json:"permissions"`
}

func ListRoles(actor Actor, orgID string) ([]RoleView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return listRoles(database.DB, orgID, nil)
}

func CreateRole(actor Actor, orgID string, in RoleInput) (*RoleView, error) {
	if in.Name == nil {
		return nil, invalid("name is required")
	}
	name, err := cleanName("name", *in.Name, 50)
	if err != nil {
		return nil, err
	}
	perms, err := cleanPermissions(in.Permissions)
	if err != nil {
		return nil, err
	}
	role := model.Role{ID: id.New(id.Role), OrgID: orgID, Name: name}
	if in.Description != nil {
		role.Description = strings.TrimSpace(*in.Description)
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := requirePermission(tx, orgID, actor, permission.RolesManage)
		if err != nil {
			return err
		}
		if !access.canGrant(false, perms) {
			return ErrForbidden
		}
		if err := tx.Create(&role).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrRoleTaken
			}
			return fmt.Errorf("create role: %w", err)
		}
		return setRolePermissions(tx, role.ID, perms)
	})
	if err != nil {
		return nil, err
	}
	return getRole(orgID, role.ID)
}

func UpdateRole(actor Actor, orgID, roleID string, in RoleInput) (*RoleView, error) {
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := requirePermission(tx, orgID, actor, permission.RolesManage)
		if err != nil {
			return err
		}
		current, err := findRole(tx, orgID, roleID)
		if err != nil {
			return err
		}
		if current.System {
			return ErrSystemRole
		}
		if !access.canGrant(false, current.Permissions) {
			return ErrForbidden
		}
		updates := map[string]any{}
		if in.Name != nil {
			name, err := cleanName("name", *in.Name, 50)
			if err != nil {
				return err
			}
			updates["name"] = name
		}
		if in.Description != nil {
			updates["description"] = strings.TrimSpace(*in.Description)
		}
		if in.Permissions != nil {
			perms, err := cleanPermissions(in.Permissions)
			if err != nil {
				return err
			}
			if !access.canGrant(false, perms) {
				return ErrForbidden
			}
			if err := setRolePermissions(tx, roleID, perms); err != nil {
				return err
			}
		}
		updates["updated_at"] = gorm.Expr("now()")
		if err := tx.Model(&model.Role{}).Where("id = ?", roleID).Updates(updates).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrRoleTaken
			}
			return fmt.Errorf("update role: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return getRole(orgID, roleID)
}

func DeleteRole(actor Actor, orgID, roleID string) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := requirePermission(tx, orgID, actor, permission.RolesManage)
		if err != nil {
			return err
		}
		role, err := findRole(tx, orgID, roleID)
		if err != nil {
			return err
		}
		if role.System {
			return ErrSystemRole
		}
		if !access.canGrant(false, role.Permissions) {
			return ErrForbidden
		}
		if err := tx.Exec(`DELETE FROM core.roles WHERE id = ?`, roleID).Error; err != nil {
			return fmt.Errorf("delete role: %w", err)
		}
		return nil
	})
}

func listRoles(db *gorm.DB, orgID string, ids []string) ([]RoleView, error) {
	query := db.Model(&model.Role{}).Where("org_id = ?", orgID)
	if ids != nil {
		query = query.Where("id IN ?", ids)
	}
	var roles []model.Role
	if err := query.Order("system DESC, name").Find(&roles).Error; err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	views := make([]RoleView, len(roles))
	byID := map[string]*RoleView{}
	roleIDs := make([]string, len(roles))
	for i, r := range roles {
		views[i] = RoleView{Role: r, Permissions: []string{}}
		byID[r.ID] = &views[i]
		roleIDs[i] = r.ID
	}
	if len(roles) == 0 {
		return views, nil
	}
	var perms []model.RolePermission
	if err := db.Where("role_id IN ?", roleIDs).Order("permission").Find(&perms).Error; err != nil {
		return nil, fmt.Errorf("list role permissions: %w", err)
	}
	for _, p := range perms {
		byID[p.RoleID].Permissions = append(byID[p.RoleID].Permissions, p.Permission)
	}
	var counts []struct {
		RoleID string
		N      int
	}
	if err := db.Raw(`SELECT role_id, count(*) AS n FROM core.membership_roles WHERE role_id IN ? GROUP BY role_id`, roleIDs).
		Scan(&counts).Error; err != nil {
		return nil, fmt.Errorf("count role members: %w", err)
	}
	for _, c := range counts {
		byID[c.RoleID].Members = c.N
	}
	return views, nil
}

func findRole(db *gorm.DB, orgID, roleID string) (*RoleView, error) {
	roles, err := listRoles(db, orgID, []string{roleID})
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, ErrNotFound
	}
	return &roles[0], nil
}

func getRole(orgID, roleID string) (*RoleView, error) {
	return findRole(database.DB, orgID, roleID)
}

func setRolePermissions(tx *gorm.DB, roleID string, perms []string) error {
	if err := tx.Exec(`DELETE FROM core.role_permissions WHERE role_id = ?`, roleID).Error; err != nil {
		return fmt.Errorf("clear role permissions: %w", err)
	}
	if len(perms) == 0 {
		return nil
	}
	rows := make([]model.RolePermission, len(perms))
	for i, p := range perms {
		rows[i] = model.RolePermission{RoleID: roleID, Permission: p}
	}
	if err := tx.Create(&rows).Error; err != nil {
		return fmt.Errorf("set role permissions: %w", err)
	}
	return nil
}

func cleanPermissions(in *[]string) ([]string, error) {
	if in == nil {
		return []string{}, nil
	}
	perms := []string{}
	for _, p := range *in {
		if !permission.Valid(p) {
			return nil, invalid("unknown permission %q", p)
		}
		if !slices.Contains(perms, p) {
			perms = append(perms, p)
		}
	}
	return perms, nil
}
