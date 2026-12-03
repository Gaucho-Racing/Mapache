package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const RefreshTTL = 30 * 24 * time.Hour

var (
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrDisabled            = errors.New("account is disabled")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
)

var now = time.Now

// dummyHash is checked when no account matches, so a login for an unknown
// email takes as long as a wrong password.
var dummyHash, _ = HashPassword("mapache-timing-equalizer")

type Session struct {
	AccessToken      string    `json:"access_token"`
	TokenType        string    `json:"token_type"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

func Login(email, password, ip, userAgent string) (*Session, error) {
	email = strings.TrimSpace(email)
	var row struct {
		ID         string
		Hash       *string
		DisabledAt *time.Time
	}
	err := database.DB.Raw(`
		SELECT u.id, p.hash, e.disabled_at
		FROM auth.users u
		JOIN auth.entities e ON e.id = u.id
		LEFT JOIN auth.user_passwords p ON p.user_id = u.id
		WHERE u.email = ?`, email).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("look up user: %w", err)
	}

	if row.ID == "" || row.Hash == nil {
		_, _ = VerifyPassword(password, dummyHash)
		recordEvent(database.DB, nil, model.AuthEventLoginFailed, &email, nil, ip, userAgent)
		return nil, ErrInvalidCredentials
	}
	ok, err := VerifyPassword(password, *row.Hash)
	if err != nil {
		return nil, fmt.Errorf("verify password for %s: %w", row.ID, err)
	}
	if !ok {
		recordEvent(database.DB, &row.ID, model.AuthEventLoginFailed, &email, nil, ip, userAgent)
		return nil, ErrInvalidCredentials
	}
	if row.DisabledAt != nil {
		recordEvent(database.DB, &row.ID, model.AuthEventLoginFailed, &email, nil, ip, userAgent)
		return nil, ErrDisabled
	}

	var session *issuedSession
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		session, err = newSession(tx, row.ID, model.EntityTypeUser, id.New(id.TokenFamily))
		if err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", row.ID).Update("last_login_at", now()).Error; err != nil {
			return fmt.Errorf("update last login: %w", err)
		}
		return insertEvent(tx, &row.ID, model.AuthEventLoginSucceeded, &email, session.jti, ip, userAgent)
	})
	if err != nil {
		return nil, err
	}
	return session.Session, nil
}

// Refresh rotates a refresh token. Each token works once; presenting one
// that was already rotated means it leaked, so every token from that login
// is revoked.
func Refresh(raw, ip, userAgent string) (*Session, error) {
	tokenID, secret, ok := strings.Cut(raw, ".")
	if !ok || tokenID == "" || secret == "" {
		return nil, ErrInvalidRefreshToken
	}

	var session *Session
	var rejected error
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var rt model.RefreshToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tokenID).Take(&rt).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rejected = ErrInvalidRefreshToken
			return nil
		}
		if err != nil {
			return fmt.Errorf("load refresh token: %w", err)
		}
		if !secretMatches(secret, rt.TokenHash) || rt.RevokedAt != nil || !now().Before(rt.ExpiresAt) {
			rejected = ErrInvalidRefreshToken
			return nil
		}
		if rt.UsedAt != nil {
			slog.Warn("refresh token reuse detected, revoking family", "entity_id", rt.EntityID, "family_id", rt.FamilyID, "ip", ip)
			rejected = ErrInvalidRefreshToken
			return revokeFamily(tx, rt.FamilyID)
		}

		var entity model.Entity
		if err := tx.Where("id = ?", rt.EntityID).Take(&entity).Error; err != nil {
			return fmt.Errorf("load entity %s: %w", rt.EntityID, err)
		}
		if entity.DisabledAt != nil {
			rejected = ErrDisabled
			return revokeFamily(tx, rt.FamilyID)
		}

		if err := tx.Model(&rt).Update("used_at", now()).Error; err != nil {
			return fmt.Errorf("mark refresh token used: %w", err)
		}
		issued, err := newSession(tx, entity.ID, entity.Type, rt.FamilyID)
		if err != nil {
			return err
		}
		session = issued.Session
		return insertEvent(tx, &entity.ID, model.AuthEventRefreshed, nil, issued.jti, ip, userAgent)
	})
	if err != nil {
		return nil, err
	}
	if rejected != nil {
		return nil, rejected
	}
	return session, nil
}

// Logout revokes every token from the presented token's login. Unknown or
// already-revoked tokens are ignored so clients can always discard a session.
func Logout(raw, ip, userAgent string) error {
	tokenID, secret, ok := strings.Cut(raw, ".")
	if !ok {
		return nil
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var rt model.RefreshToken
		err := tx.Where("id = ?", tokenID).Take(&rt).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("load refresh token: %w", err)
		}
		if !secretMatches(secret, rt.TokenHash) || rt.RevokedAt != nil {
			return nil
		}
		if err := revokeFamily(tx, rt.FamilyID); err != nil {
			return err
		}
		return insertEvent(tx, &rt.EntityID, model.AuthEventLoggedOut, nil, nil, ip, userAgent)
	})
}

type issuedSession struct {
	*Session
	jti *string
}

// Refresh tokens are "<token id>.<secret>". Only a SHA-256 of the secret is
// stored; it is 256 random bits, so a slow hash adds nothing.
func newSession(tx *gorm.DB, entityID string, entityType model.EntityType, familyID string) (*issuedSession, error) {
	access, jti, accessExpires, err := IssueAccessToken(entityID, entityType)
	if err != nil {
		return nil, err
	}
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	sum := sha256.Sum256([]byte(secret))
	rt := model.RefreshToken{
		ID:        id.New(id.RefreshToken),
		EntityID:  entityID,
		FamilyID:  familyID,
		TokenHash: sum[:],
		ExpiresAt: now().Add(RefreshTTL),
	}
	if err := tx.Create(&rt).Error; err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	return &issuedSession{
		Session: &Session{
			AccessToken:      access,
			TokenType:        "Bearer",
			ExpiresAt:        accessExpires,
			RefreshToken:     rt.ID + "." + secret,
			RefreshExpiresAt: rt.ExpiresAt,
		},
		jti: &jti,
	}, nil
}

func revokeFamily(tx *gorm.DB, familyID string) error {
	err := tx.Model(&model.RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Update("revoked_at", now()).Error
	if err != nil {
		return fmt.Errorf("revoke token family %s: %w", familyID, err)
	}
	return nil
}

func secretMatches(secret string, stored []byte) bool {
	sum := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(sum[:], stored) == 1
}

func insertEvent(tx *gorm.DB, entityID *string, kind model.AuthEventKind, email, jti *string, ip, userAgent string) error {
	err := tx.Create(&model.AuthEvent{
		ID:        id.New(id.AuthEvent),
		EntityID:  entityID,
		Event:     kind,
		Method:    model.AuthMethodPassword,
		Email:     email,
		TokenJTI:  jti,
		IP:        ip,
		UserAgent: userAgent,
	}).Error
	if err != nil {
		return fmt.Errorf("record %s event: %w", kind, err)
	}
	return nil
}

// recordEvent is for failure paths, where losing the audit row must not
// change the response.
func recordEvent(tx *gorm.DB, entityID *string, kind model.AuthEventKind, email, jti *string, ip, userAgent string) {
	if err := insertEvent(tx, entityID, kind, email, jti, ip, userAgent); err != nil {
		slog.Error("failed to record auth event", "event", kind, "error", err)
	}
}
