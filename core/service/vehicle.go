package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

var ErrArchived = errors.New("this vehicle is archived; unarchive it to make changes")

type VehicleInput struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
}

func ListVehicles(actor Actor, orgID string) ([]model.Vehicle, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	vehicles := []model.Vehicle{}
	err := database.DB.Where("org_id = ?", orgID).
		Order("archived_at IS NOT NULL, created_at DESC").Find(&vehicles).Error
	if err != nil {
		return nil, fmt.Errorf("list vehicles: %w", err)
	}
	return vehicles, nil
}

func GetVehicle(actor Actor, orgID, vehicleID string) (*model.Vehicle, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return getVehicle(database.DB, orgID, vehicleID)
}

func CreateVehicle(actor Actor, orgID string, in VehicleInput) (*model.Vehicle, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return nil, err
	}
	if in.Name == nil || in.Slug == nil {
		return nil, invalid("name and slug are required")
	}
	name, err := cleanName("name", *in.Name, 100)
	if err != nil {
		return nil, err
	}
	slug, err := cleanVehicleSlug(*in.Slug)
	if err != nil {
		return nil, err
	}
	description, err := cleanDescription(in.Description)
	if err != nil {
		return nil, err
	}

	vehicle := model.Vehicle{
		ID: id.New(id.Vehicle), OrgID: orgID, Slug: slug, Name: name, Description: description, CreatedBy: &actor.ID,
	}
	if err := database.DB.Create(&vehicle).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrSlugTaken
		}
		return nil, fmt.Errorf("create vehicle: %w", err)
	}
	return getVehicle(database.DB, orgID, vehicle.ID)
}

func UpdateVehicle(actor Actor, orgID, vehicleID string, in VehicleInput) (*model.Vehicle, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return nil, err
	}
	vehicle, err := getVehicle(database.DB, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	if vehicle.ArchivedAt != nil {
		return nil, ErrArchived
	}
	updates := map[string]any{}
	if in.Name != nil {
		if updates["name"], err = cleanName("name", *in.Name, 100); err != nil {
			return nil, err
		}
	}
	if in.Slug != nil {
		if updates["slug"], err = cleanVehicleSlug(*in.Slug); err != nil {
			return nil, err
		}
	}
	if in.Description != nil {
		if updates["description"], err = cleanDescription(in.Description); err != nil {
			return nil, err
		}
	}
	if len(updates) > 0 {
		updates["updated_at"] = gorm.Expr("now()")
		err := database.DB.Model(&model.Vehicle{}).Where("org_id = ? AND id = ?", orgID, vehicleID).Updates(updates).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrSlugTaken
		}
		if err != nil {
			return nil, fmt.Errorf("update vehicle: %w", err)
		}
	}
	return getVehicle(database.DB, orgID, vehicleID)
}

// ArchiveVehicle also clears the organization's default when it pointed here,
// since an archived vehicle can't be the default.
func ArchiveVehicle(actor Actor, orgID, vehicleID string) (*model.Vehicle, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return nil, err
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := getVehicle(tx, orgID, vehicleID); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE core.vehicles SET archived_at = now(), updated_at = now()
			WHERE org_id = ? AND id = ? AND archived_at IS NULL`, orgID, vehicleID).Error; err != nil {
			return fmt.Errorf("archive vehicle: %w", err)
		}
		if err := tx.Exec(`UPDATE core.organizations SET default_vehicle_id = NULL, updated_at = now()
			WHERE id = ? AND default_vehicle_id = ?`, orgID, vehicleID).Error; err != nil {
			return fmt.Errorf("clear default vehicle: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return getVehicle(database.DB, orgID, vehicleID)
}

func UnarchiveVehicle(actor Actor, orgID, vehicleID string) (*model.Vehicle, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return nil, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	if err := database.DB.Exec(`UPDATE core.vehicles SET archived_at = NULL, updated_at = now()
		WHERE org_id = ? AND id = ? AND archived_at IS NOT NULL`, orgID, vehicleID).Error; err != nil {
		return nil, fmt.Errorf("unarchive vehicle: %w", err)
	}
	return getVehicle(database.DB, orgID, vehicleID)
}

func getVehicle(db *gorm.DB, orgID, vehicleID string) (*model.Vehicle, error) {
	var vehicle model.Vehicle
	err := db.Where("org_id = ? AND id = ?", orgID, vehicleID).Take(&vehicle).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get vehicle: %w", err)
	}
	return &vehicle, nil
}

func cleanVehicleSlug(slug string) (string, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if len(slug) < 2 || len(slug) > 40 || !slugPattern.MatchString(slug) {
		return "", invalid("slug must be 2 to 40 lowercase letters, numbers and single hyphens")
	}
	return slug, nil
}

func cleanDescription(value *string) (string, error) {
	if value == nil {
		return "", nil
	}
	v := strings.TrimSpace(*value)
	if len([]rune(v)) > 500 {
		return "", invalid("description must be at most 500 characters")
	}
	return v, nil
}
