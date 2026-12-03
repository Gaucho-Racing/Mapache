package service

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound  = errors.New("user not found")
	ErrEmailTaken    = errors.New("email is already registered")
	ErrInvalidEmail  = errors.New("invalid email address")
	ErrInvalidName   = errors.New("name is required")
	ErrPasswordLen   = errors.New("password must be 8 to 256 characters")
	ErrWrongPassword = errors.New("current password is incorrect")
)

func GetAllUsers() ([]model.User, error) {
	users := []model.User{}
	if err := database.DB.Order("name").Find(&users).Error; err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

func GetUser(userID string) (*model.User, error) {
	var user model.User
	err := database.DB.Where("id = ?", userID).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user %s: %w", userID, err)
	}
	return &user, nil
}

type UserUpdate struct {
	Name      *string `json:"name"`
	AvatarURL *string `json:"avatar_url"`
}

func UpdateUser(userID string, update UserUpdate) (*model.User, error) {
	user, err := GetUser(userID)
	if err != nil {
		return nil, err
	}
	if update.Name != nil {
		name := strings.TrimSpace(*update.Name)
		if name == "" {
			return nil, ErrInvalidName
		}
		user.Name = name
	}
	if update.AvatarURL != nil {
		avatar := strings.TrimSpace(*update.AvatarURL)
		if avatar == "" {
			user.AvatarURL = nil
		} else {
			user.AvatarURL = &avatar
		}
	}
	err = database.DB.Model(user).Select("name", "avatar_url", "updated_at").Updates(user).Error
	if err != nil {
		return nil, fmt.Errorf("update user %s: %w", userID, err)
	}
	return user, nil
}

// ChangePassword also revokes every refresh token the user holds, so other
// sessions have to log in again with the new password.
func ChangePassword(userID, currentPassword, newPassword string) error {
	if n := len([]rune(newPassword)); n < 8 || n > 256 {
		return ErrPasswordLen
	}
	var stored model.UserPassword
	err := database.DB.Where("user_id = ?", userID).Take(&stored).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("load password for %s: %w", userID, err)
	}
	ok, err := VerifyPassword(currentPassword, stored.Hash)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWrongPassword
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&stored).Update("hash", hash).Error; err != nil {
			return fmt.Errorf("store password: %w", err)
		}
		err := tx.Model(&model.RefreshToken{}).
			Where("entity_id = ? AND revoked_at IS NULL", userID).
			Update("revoked_at", now()).Error
		if err != nil {
			return fmt.Errorf("revoke sessions for %s: %w", userID, err)
		}
		return nil
	})
}

func CreateUser(email, name, password string) (*model.User, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || addr.Name != "" {
		return nil, ErrInvalidEmail
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	if n := len([]rune(password)); n < 8 || n > 256 {
		return nil, ErrPasswordLen
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	user := &model.User{ID: id.New(id.User), Email: addr.Address, Name: name}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.Entity{ID: user.ID, Type: model.EntityTypeUser}).Error; err != nil {
			return fmt.Errorf("create entity: %w", err)
		}
		if err := tx.Create(user).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrEmailTaken
			}
			return fmt.Errorf("create user: %w", err)
		}
		if err := tx.Create(&model.UserPassword{UserID: user.ID, Hash: hash}).Error; err != nil {
			return fmt.Errorf("store password: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}
