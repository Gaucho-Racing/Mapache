package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/auth/password"
	"github.com/gaucho-racing/mapache/auth/token"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	RefreshTTL        = 30 * 24 * time.Hour
	MinPasswordLength = 8
	MaxPasswordLength = 256
)

var (
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrDisabled            = errors.New("account is disabled")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	ErrNotFound            = errors.New("not found")
	ErrEmailTaken          = errors.New("email is already registered")
	ErrInvalidEmail        = errors.New("invalid email address")
	ErrInvalidName         = errors.New("name is required")
	ErrPasswordLength      = fmt.Errorf("password must be %d to %d characters", MinPasswordLength, MaxPasswordLength)
)

// RequestMeta is what the audit log records about the caller.
type RequestMeta struct {
	IP        string
	UserAgent string
}

type Session struct {
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

type Service struct {
	db     *gorm.DB
	signer *token.Signer
	log    *slog.Logger
	now    func() time.Time
	// dummyHash is verified against when no account matches, so a login
	// for an unknown email costs the same as a wrong password.
	dummyHash string
}

func New(db *gorm.DB, signer *token.Signer, log *slog.Logger) (*Service, error) {
	dummy, err := password.Hash("mapache-timing-equalizer")
	if err != nil {
		return nil, err
	}
	return &Service{db: db, signer: signer, log: log, now: time.Now, dummyHash: dummy}, nil
}

func (s *Service) Signer() *token.Signer { return s.signer }

type loginRow struct {
	ID         string
	Hash       *string
	DisabledAt *time.Time
}

func (s *Service) Login(ctx context.Context, email, pw string, meta RequestMeta) (*Session, error) {
	email = strings.TrimSpace(email)
	var row loginRow
	err := s.db.WithContext(ctx).Raw(`
		SELECT u.id, p.hash, e.disabled_at
		FROM auth.users u
		JOIN auth.entities e ON e.id = u.id
		LEFT JOIN auth.user_passwords p ON p.user_id = u.id
		WHERE u.email = ?`, email).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("look up user: %w", err)
	}

	if row.ID == "" || row.Hash == nil {
		_, _ = password.Verify(pw, s.dummyHash)
		s.recordEvent(ctx, s.db, nil, model.AuthEventLoginFailed, &email, nil, meta)
		return nil, ErrInvalidCredentials
	}
	ok, err := password.Verify(pw, *row.Hash)
	if err != nil {
		return nil, fmt.Errorf("verify password for %s: %w", row.ID, err)
	}
	if !ok {
		s.recordEvent(ctx, s.db, &row.ID, model.AuthEventLoginFailed, &email, nil, meta)
		return nil, ErrInvalidCredentials
	}
	if row.DisabledAt != nil {
		s.recordEvent(ctx, s.db, &row.ID, model.AuthEventLoginFailed, &email, nil, meta)
		return nil, ErrDisabled
	}

	access, err := s.signer.Issue(row.ID, model.EntityTypeUser)
	if err != nil {
		return nil, err
	}
	var refresh string
	var refreshExpires time.Time
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		refresh, refreshExpires, err = s.mintRefreshToken(tx, row.ID, id.New(id.TokenFamily))
		if err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", row.ID).Update("last_login_at", s.now()).Error; err != nil {
			return fmt.Errorf("update last login: %w", err)
		}
		return s.insertEvent(tx, &row.ID, model.AuthEventLoginSucceeded, &email, &access.JTI, meta)
	})
	if err != nil {
		return nil, err
	}
	return &Session{
		AccessToken:      access.Token,
		AccessExpiresAt:  access.ExpiresAt,
		RefreshToken:     refresh,
		RefreshExpiresAt: refreshExpires,
	}, nil
}

// Refresh rotates a refresh token. Each token is single use; presenting one
// that was already rotated means it leaked, so the whole family is revoked
// and both the attacker and the legitimate client must log in again.
func (s *Service) Refresh(ctx context.Context, raw string, meta RequestMeta) (*Session, error) {
	tokenID, secret, ok := parseRefreshToken(raw)
	if !ok {
		return nil, ErrInvalidRefreshToken
	}

	var (
		session  *Session
		rejected error
	)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rt model.RefreshToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tokenID).Take(&rt).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rejected = ErrInvalidRefreshToken
			return nil
		}
		if err != nil {
			return fmt.Errorf("load refresh token: %w", err)
		}
		if !secretMatches(secret, rt.TokenHash) || rt.RevokedAt != nil {
			rejected = ErrInvalidRefreshToken
			return nil
		}
		now := s.now()
		if rt.UsedAt != nil {
			s.log.WarnContext(ctx, "refresh token reuse detected; revoking family",
				"entity_id", rt.EntityID, "family_id", rt.FamilyID, "token_id", rt.ID, "ip", meta.IP)
			rejected = ErrInvalidRefreshToken
			return s.revokeFamily(tx, rt.FamilyID)
		}
		if !now.Before(rt.ExpiresAt) {
			rejected = ErrInvalidRefreshToken
			return nil
		}

		var entity model.Entity
		if err := tx.Where("id = ?", rt.EntityID).Take(&entity).Error; err != nil {
			return fmt.Errorf("load entity %s: %w", rt.EntityID, err)
		}
		if entity.DisabledAt != nil {
			rejected = ErrDisabled
			return s.revokeFamily(tx, rt.FamilyID)
		}

		if err := tx.Model(&rt).Update("used_at", now).Error; err != nil {
			return fmt.Errorf("mark refresh token used: %w", err)
		}
		refresh, refreshExpires, err := s.mintRefreshToken(tx, entity.ID, rt.FamilyID)
		if err != nil {
			return err
		}
		access, err := s.signer.Issue(entity.ID, entity.Type)
		if err != nil {
			return err
		}
		if err := s.insertEvent(tx, &entity.ID, model.AuthEventRefreshed, nil, &access.JTI, meta); err != nil {
			return err
		}
		session = &Session{
			AccessToken:      access.Token,
			AccessExpiresAt:  access.ExpiresAt,
			RefreshToken:     refresh,
			RefreshExpiresAt: refreshExpires,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rejected != nil {
		return nil, rejected
	}
	return session, nil
}

// Logout revokes the presented token's family. It succeeds for unknown or
// already-revoked tokens so clients can always discard their session.
func (s *Service) Logout(ctx context.Context, raw string, meta RequestMeta) error {
	tokenID, secret, ok := parseRefreshToken(raw)
	if !ok {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
		if err := s.revokeFamily(tx, rt.FamilyID); err != nil {
			return err
		}
		return s.insertEvent(tx, &rt.EntityID, model.AuthEventLoggedOut, nil, nil, meta)
	})
}

type Identity struct {
	Entity model.Entity `json:"entity"`
	User   *model.User  `json:"user"`
}

func (s *Service) Identity(ctx context.Context, entityID string) (*Identity, error) {
	var out Identity
	err := s.db.WithContext(ctx).Where("id = ?", entityID).Take(&out.Entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load entity %s: %w", entityID, err)
	}
	if out.Entity.DisabledAt != nil {
		return nil, ErrDisabled
	}
	if out.Entity.Type != model.EntityTypeUser {
		return &out, nil
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", entityID).Take(&user).Error; err != nil {
		return nil, fmt.Errorf("load user %s: %w", entityID, err)
	}
	out.User = &user
	return &out, nil
}

func (s *Service) CreateUser(ctx context.Context, email, name, pw string) (*model.User, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || addr.Name != "" {
		return nil, ErrInvalidEmail
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	if n := len([]rune(pw)); n < MinPasswordLength || n > MaxPasswordLength {
		return nil, ErrPasswordLength
	}
	hash, err := password.Hash(pw)
	if err != nil {
		return nil, err
	}

	user := &model.User{ID: id.New(id.User), Email: addr.Address, Name: name}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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

// Refresh tokens are "<token id>.<secret>". Only a SHA-256 of the secret is
// stored; it is 256 random bits, so a slow KDF adds nothing.
func (s *Service) mintRefreshToken(tx *gorm.DB, entityID, familyID string) (string, time.Time, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", time.Time{}, fmt.Errorf("generate refresh token: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(secret)
	sum := sha256.Sum256([]byte(encoded))
	rt := model.RefreshToken{
		ID:        id.New(id.RefreshToken),
		EntityID:  entityID,
		FamilyID:  familyID,
		TokenHash: sum[:],
		ExpiresAt: s.now().Add(RefreshTTL),
	}
	if err := tx.Create(&rt).Error; err != nil {
		return "", time.Time{}, fmt.Errorf("store refresh token: %w", err)
	}
	return rt.ID + "." + encoded, rt.ExpiresAt, nil
}

func (s *Service) revokeFamily(tx *gorm.DB, familyID string) error {
	err := tx.Model(&model.RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Update("revoked_at", s.now()).Error
	if err != nil {
		return fmt.Errorf("revoke token family %s: %w", familyID, err)
	}
	return nil
}

func (s *Service) insertEvent(tx *gorm.DB, entityID *string, kind model.AuthEventKind, email, jti *string, meta RequestMeta) error {
	ev := model.AuthEvent{
		ID:        id.New(id.AuthEvent),
		EntityID:  entityID,
		Event:     kind,
		Method:    model.AuthMethodPassword,
		Email:     email,
		TokenJTI:  jti,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
	}
	if err := tx.Create(&ev).Error; err != nil {
		return fmt.Errorf("record %s event: %w", kind, err)
	}
	return nil
}

// recordEvent is for failure paths, where losing the audit row must not
// change the response the caller gets.
func (s *Service) recordEvent(ctx context.Context, db *gorm.DB, entityID *string, kind model.AuthEventKind, email, jti *string, meta RequestMeta) {
	if err := s.insertEvent(db.WithContext(ctx), entityID, kind, email, jti, meta); err != nil {
		s.log.ErrorContext(ctx, "failed to record auth event", "event", kind, "error", err)
	}
}

func parseRefreshToken(raw string) (tokenID, secret string, ok bool) {
	tokenID, secret, ok = strings.Cut(raw, ".")
	if !ok || tokenID == "" || secret == "" {
		return "", "", false
	}
	if p, err := id.PrefixOf(tokenID); err != nil || p != id.RefreshToken {
		return "", "", false
	}
	return tokenID, secret, true
}

func secretMatches(secret string, stored []byte) bool {
	sum := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(sum[:], stored) == 1
}
