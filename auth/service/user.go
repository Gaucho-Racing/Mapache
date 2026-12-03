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
	ErrUserNotFound = errors.New("user not found")
	ErrEmailTaken   = errors.New("email is already registered")
	ErrInvalidEmail = errors.New("invalid email address")
	ErrInvalidName  = errors.New("name is required")
	ErrPasswordLen  = errors.New("password must be 8 to 256 characters")
)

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
