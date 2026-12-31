package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// defaultRoles are created with every organization. Only the system role is
// special; the rest are ordinary roles members can edit or delete.
var defaultRoles = []struct {
	Name        string
	Description string
	System      bool
	Permissions []permission.Permission
}{
	{"Owner", "Full access to everything, including deleting the organization", true, nil},
	{"Admin", "Manage the organization, its roles and its members", false, []permission.Permission{
		permission.OrgUpdate, permission.RolesManage, permission.MembersManage, permission.MembersInvite,
		permission.VehiclesManage, permission.DevicesManage, permission.CANManage, permission.CANReview, permission.CANBypass,
		permission.DashboardsCreate, permission.DashboardsManage,
	}},
	{"Member", "Access to the organization's data", false, []permission.Permission{permission.DashboardsCreate}},
}

type OrgInput struct {
	Name  *string `json:"name"`
	Slug  *string `json:"slug"`
	Units *string `json:"units"`
}

const (
	UnitsMetric   = "metric"
	UnitsImperial = "imperial"
)

func checkUnits(units string) error {
	if units != UnitsMetric && units != UnitsImperial {
		return invalid("units must be metric or imperial")
	}
	return nil
}

func CreateOrg(actor Actor, in OrgInput) (*model.Organization, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	if in.Name == nil || in.Slug == nil {
		return nil, invalid("name and slug are required")
	}
	name, err := cleanName("name", *in.Name, 100)
	if err != nil {
		return nil, err
	}
	slug, err := cleanSlug(*in.Slug)
	if err != nil {
		return nil, err
	}
	org := model.Organization{ID: id.New(id.Organization), Name: name, Slug: slug, CreatedBy: &actor.ID}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&org).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrSlugTaken
			}
			return fmt.Errorf("create organization: %w", err)
		}
		var ownerRole string
		for _, r := range defaultRoles {
			role := model.Role{ID: id.New(id.Role), OrgID: org.ID, Name: r.Name, Description: r.Description, System: r.System}
			if err := tx.Create(&role).Error; err != nil {
				return fmt.Errorf("create role %s: %w", r.Name, err)
			}
			if err := setRolePermissions(tx, role.ID, toStrings(r.Permissions)); err != nil {
				return err
			}
			if r.System {
				ownerRole = role.ID
			}
		}
		if err := tx.Create(&model.Membership{OrgID: org.ID, EntityID: actor.ID, EntityType: actor.Type}).Error; err != nil {
			return fmt.Errorf("add creator: %w", err)
		}
		if err := tx.Create(&model.MembershipRole{OrgID: org.ID, EntityID: actor.ID, RoleID: ownerRole}).Error; err != nil {
			return fmt.Errorf("make creator owner: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return getOrg(org.ID)
}

func ListOrgs(actor Actor) ([]model.Organization, error) {
	orgs := []model.Organization{}
	err := database.DB.Raw(`
		SELECT o.* FROM core.organizations o
		JOIN core.memberships m ON m.org_id = o.id
		WHERE m.entity_id = ?
		ORDER BY o.name`, actor.ID).Scan(&orgs).Error
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}
	return orgs, nil
}

func GetOrg(actor Actor, orgID string) (*model.Organization, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return getOrg(orgID)
}

func UpdateOrg(actor Actor, orgID string, in OrgInput) (*model.Organization, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.OrgUpdate); err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if in.Name != nil {
		name, err := cleanName("name", *in.Name, 100)
		if err != nil {
			return nil, err
		}
		updates["name"] = name
	}
	if in.Slug != nil {
		slug, err := cleanSlug(*in.Slug)
		if err != nil {
			return nil, err
		}
		updates["slug"] = slug
	}
	if in.Units != nil {
		if err := checkUnits(*in.Units); err != nil {
			return nil, err
		}
		updates["units"] = *in.Units
	}
	if len(updates) > 0 {
		updates["updated_at"] = gorm.Expr("now()")
		err := database.DB.Model(&model.Organization{}).Where("id = ?", orgID).Updates(updates).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrSlugTaken
		}
		if err != nil {
			return nil, fmt.Errorf("update organization: %w", err)
		}
	}
	return getOrg(orgID)
}

func DeleteOrg(actor Actor, orgID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.OrgDelete); err != nil {
		return err
	}
	var kafkaKeys []string
	err := database.DB.Raw(`SELECT api_key_id FROM core.device_vehicles WHERE org_id = ? AND kafka_enabled_at IS NOT NULL`, orgID).
		Scan(&kafkaKeys).Error
	if err != nil {
		return fmt.Errorf("list kafka keys: %w", err)
	}
	// Device entities live in auth and outlast the organization, so shut them
	// off before their device rows cascade away.
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		devices := `SELECT entity_id FROM core.devices WHERE org_id = ?`
		if err := tx.Exec(`UPDATE auth.api_keys SET revoked_at = now(), revoked_by = ? WHERE revoked_at IS NULL AND entity_id IN (`+devices+`)`,
			actor.ID, orgID).Error; err != nil {
			return fmt.Errorf("revoke device keys: %w", err)
		}
		if err := tx.Exec(`UPDATE auth.entities SET disabled_at = now() WHERE disabled_at IS NULL AND id IN (`+devices+`)`, orgID).Error; err != nil {
			return fmt.Errorf("disable devices: %w", err)
		}
		if err := tx.Exec(`DELETE FROM core.organizations WHERE id = ?`, orgID).Error; err != nil {
			return fmt.Errorf("delete organization: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, keyID := range kafkaKeys {
		releaseKafka(keyID)
	}
	return nil
}

func getOrg(orgID string) (*model.Organization, error) {
	var org model.Organization
	err := database.DB.Where("id = ?", orgID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	return &org, nil
}

func cleanSlug(slug string) (string, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if len(slug) < 3 || len(slug) > 40 || !slugPattern.MatchString(slug) {
		return "", invalid("slug must be 3 to 40 lowercase letters, numbers and single hyphens")
	}
	return slug, nil
}

func toStrings(perms []permission.Permission) []string {
	out := make([]string, len(perms))
	for i, p := range perms {
		out[i] = string(p)
	}
	return out
}
