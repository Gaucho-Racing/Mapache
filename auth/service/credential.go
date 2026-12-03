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
	ErrEmailTaken    = errors.New("email is already registered")
	ErrInvalidEmail  = errors.New("invalid email address")
	ErrPasswordLen   = errors.New("password must be 8 to 256 characters")
	ErrWrongPassword = errors.New("current password is incorrect")
	ErrNoPasswordSet = errors.New("account has no password")
)

func Register(email, password string) (*model.PasswordCredential, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || addr.Name != "" {
		return nil, ErrInvalidEmail
	}
	if !validPasswordLength(password) {
		return nil, ErrPasswordLen
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	credential := &model.PasswordCredential{
		EntityID:   id.New(id.User),
		EntityType: model.EntityTypeUser,
		Email:      addr.Address,
		Hash:       hash,
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.Entity{ID: credential.EntityID, Type: model.EntityTypeUser}).Error; err != nil {
			return fmt.Errorf("create entity: %w", err)
		}
		if err := tx.Create(credential).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrEmailTaken
			}
			return fmt.Errorf("create password credential: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return credential, nil
}

// ChangePassword also revokes every session the entity has, so other devices
// have to log in again with the new password.
func ChangePassword(entityID, currentPassword, newPassword, ip, userAgent string) error {
	if !validPasswordLength(newPassword) {
		return ErrPasswordLen
	}
	var credential model.PasswordCredential
	err := database.DB.Where("entity_id = ?", entityID).Take(&credential).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNoPasswordSet
	}
	if err != nil {
		return fmt.Errorf("load password for %s: %w", entityID, err)
	}
	ok, err := VerifyPassword(currentPassword, credential.Hash)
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
		if err := tx.Model(&credential).Updates(map[string]any{"hash": hash, "updated_at": now()}).Error; err != nil {
			return fmt.Errorf("store password: %w", err)
		}
		var sessions []model.Session
		if err := tx.Where("entity_id = ? AND revoked_at IS NULL", entityID).Find(&sessions).Error; err != nil {
			return fmt.Errorf("load sessions for %s: %w", entityID, err)
		}
		for i := range sessions {
			if err := revokeSession(tx, &sessions[i], model.RevokeReasonPasswordChange, ip, userAgent); err != nil {
				return err
			}
		}
		return nil
	})
}

func validPasswordLength(password string) bool {
	n := len([]rune(password))
	return n >= 8 && n <= 256
}
