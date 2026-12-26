package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

type ProfileInput struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// UserView is an entity with its profile. Profile fields are null until the
// user saves one, so every entity can be read as a user.
type UserView struct {
	EntityID  string       `json:"entity_id"`
	Entity    model.Entity `json:"entity"`
	FirstName *string      `json:"first_name"`
	LastName  *string      `json:"last_name"`
	AvatarURL *string      `json:"avatar_url"`
	Units     *string      `json:"units"`
	CreatedAt *time.Time   `json:"created_at"`
	UpdatedAt *time.Time   `json:"updated_at"`
}

func GetProfile(entityID string) (*UserView, error) {
	var entity model.Entity
	err := database.DB.Where("id = ?", entityID).Take(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get entity: %w", err)
	}
	view := &UserView{EntityID: entity.ID, Entity: entity}
	var user model.User
	err = database.DB.Where("entity_id = ?", entityID).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return view, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}
	view.FirstName, view.LastName, view.AvatarURL, view.Units = &user.FirstName, &user.LastName, user.AvatarURL, user.Units
	view.CreatedAt, view.UpdatedAt = &user.CreatedAt, &user.UpdatedAt
	return view, nil
}

// GetUser shows a profile to its owner and to anyone sharing an organization.
func GetUser(actor Actor, entityID string) (*UserView, error) {
	if entityID != actor.ID {
		var shared int64
		if err := database.DB.Raw(`
			SELECT count(*) FROM core.memberships a
			JOIN core.memberships b ON b.org_id = a.org_id
			WHERE a.entity_id = ? AND b.entity_id = ?`, actor.ID, entityID).Scan(&shared).Error; err != nil {
			return nil, fmt.Errorf("check shared organization: %w", err)
		}
		if shared == 0 {
			return nil, ErrNotFound
		}
	}
	return GetProfile(entityID)
}

func SaveProfile(actor Actor, in ProfileInput) (*UserView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	first, err := cleanName("first_name", in.FirstName, 100)
	if err != nil {
		return nil, err
	}
	last, err := cleanName("last_name", in.LastName, 100)
	if err != nil {
		return nil, err
	}
	err = database.DB.Exec(`
		INSERT INTO core.users (entity_id, first_name, last_name)
		VALUES (?, ?, ?)
		ON CONFLICT (entity_id) DO UPDATE
		SET first_name = EXCLUDED.first_name, last_name = EXCLUDED.last_name, updated_at = now()`,
		actor.ID, first, last).Error
	if err != nil {
		return nil, fmt.Errorf("save profile: %w", err)
	}
	return GetProfile(actor.ID)
}

type UnitsInput struct {
	Units *string `json:"units"`
}

// SaveUnits sets the units a user sees everywhere, or clears them to follow
// each organization's choice.
func SaveUnits(actor Actor, in UnitsInput) (*UserView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	if in.Units != nil {
		if err := checkUnits(*in.Units); err != nil {
			return nil, err
		}
	}
	result := database.DB.Exec(`UPDATE core.users SET units = ?, updated_at = now() WHERE entity_id = ?`, in.Units, actor.ID)
	if result.Error != nil {
		return nil, fmt.Errorf("save units: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, ErrNoProfile
	}
	return GetProfile(actor.ID)
}

func cleanName(field, value string, max int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > max {
		return "", invalid("%s must be between 1 and %d characters", field, max)
	}
	return value, nil
}
