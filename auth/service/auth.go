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

// SessionTTL is how long a login lasts. Refreshing never extends it.
const SessionTTL = 7 * 24 * time.Hour

var (
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrDisabled            = errors.New("account is disabled")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
)

var passwordMethod = model.AuthMethodPassword

// dummyHash is checked when no account matches, so a login for an unknown
// email takes as long as a wrong password.
var dummyHash, _ = HashPassword("mapache-timing-equalizer")

// Session follows the OAuth 2.0 token response (RFC 6749 §5.1). The session
// end is absolute because refreshing never extends it.
type Session struct {
	AccessToken      string    `json:"access_token"`
	TokenType        string    `json:"token_type"`
	ExpiresIn        int64     `json:"expires_in"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	SessionID        string    `json:"session_id"`
}

func Login(email, password, ip, userAgent string) (*Session, error) {
	email = strings.TrimSpace(email)
	var row struct {
		ID              string
		Hash            string
		DisabledAt      *time.Time
		EmailVerifiedAt *time.Time
	}
	err := database.DB.Raw(`
		SELECT e.id, p.hash, e.disabled_at, e.email_verified_at
		FROM auth.password_credentials p
		JOIN auth.entities e ON e.id = p.entity_id
		WHERE e.email = ?`, email).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("look up credential: %w", err)
	}

	if row.ID == "" {
		_, _ = VerifyPassword(password, dummyHash)
		recordEvent(database.DB, event{Kind: model.AuthEventLoginFailed, Method: &passwordMethod, Email: &email, IP: ip, UserAgent: userAgent})
		return nil, ErrInvalidCredentials
	}
	ok, err := VerifyPassword(password, row.Hash)
	if err != nil {
		return nil, fmt.Errorf("verify password for %s: %w", row.ID, err)
	}
	if !ok {
		recordEvent(database.DB, event{EntityID: &row.ID, Kind: model.AuthEventLoginFailed, Method: &passwordMethod, Email: &email, IP: ip, UserAgent: userAgent})
		return nil, ErrInvalidCredentials
	}
	if row.DisabledAt != nil {
		recordEvent(database.DB, event{EntityID: &row.ID, Kind: model.AuthEventLoginFailed, Method: &passwordMethod, Email: &email, IP: ip, UserAgent: userAgent})
		return nil, ErrDisabled
	}

	var issued *issuedSession
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		session := model.Session{
			ID:         id.New(id.Session),
			EntityID:   row.ID,
			IP:         ip,
			UserAgent:  userAgent,
			ExpiresAt:  time.Now().Add(SessionTTL).Truncate(time.Second),
			LastSeenAt: time.Now(),
		}
		if err := tx.Create(&session).Error; err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		var err error
		issued, err = issueTokens(tx, &session, model.EntityTypeUser, row.EmailVerifiedAt != nil)
		if err != nil {
			return err
		}
		return insertEvent(tx, event{
			EntityID: &row.ID, SessionID: &session.ID, Kind: model.AuthEventLoginSucceeded,
			Method: &passwordMethod, Email: &email, JTI: &issued.jti, IP: ip, UserAgent: userAgent,
		})
	})
	if err != nil {
		return nil, err
	}
	return issued.Session, nil
}

// Refresh exchanges a refresh token for a new one in the same session. Each
// token works once; presenting one that was already used means it leaked, so
// the whole session is revoked.
func Refresh(raw, ip, userAgent string) (*Session, error) {
	tokenID, secret, ok := strings.Cut(raw, ".")
	if !ok || tokenID == "" || secret == "" {
		return nil, ErrInvalidRefreshToken
	}

	var result *Session
	var rejected error
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var rt model.RefreshToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tokenID).Take(&rt).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !secretMatches(secret, rt.TokenHash)) {
			rejected = ErrInvalidRefreshToken
			return nil
		}
		if err != nil {
			return fmt.Errorf("load refresh token: %w", err)
		}

		var session model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", rt.SessionID).Take(&session).Error; err != nil {
			return fmt.Errorf("load session %s: %w", rt.SessionID, err)
		}
		if session.RevokedAt != nil || !time.Now().Before(session.ExpiresAt) {
			rejected = ErrInvalidRefreshToken
			return nil
		}
		if rt.UsedAt != nil {
			slog.Warn("refresh token reuse detected, revoking session", "entity_id", session.EntityID, "session_id", session.ID, "ip", ip)
			rejected = ErrInvalidRefreshToken
			return revokeSession(tx, &session, model.RevokeReasonReuse, ip, userAgent)
		}

		var entity model.Entity
		if err := tx.Where("id = ?", session.EntityID).Take(&entity).Error; err != nil {
			return fmt.Errorf("load entity %s: %w", session.EntityID, err)
		}
		if entity.DisabledAt != nil {
			rejected = ErrDisabled
			return revokeSession(tx, &session, model.RevokeReasonDisabled, ip, userAgent)
		}

		if err := tx.Model(&rt).Update("used_at", time.Now()).Error; err != nil {
			return fmt.Errorf("mark refresh token used: %w", err)
		}
		if err := tx.Model(&session).Update("last_seen_at", time.Now()).Error; err != nil {
			return fmt.Errorf("touch session %s: %w", session.ID, err)
		}
		issued, err := issueTokens(tx, &session, entity.Type, entity.EmailVerifiedAt != nil)
		if err != nil {
			return err
		}
		result = issued.Session
		return insertEvent(tx, event{
			EntityID: &entity.ID, SessionID: &session.ID, Kind: model.AuthEventRefreshed,
			JTI: &issued.jti, IP: ip, UserAgent: userAgent,
		})
	})
	if err != nil {
		return nil, err
	}
	if rejected != nil {
		return nil, rejected
	}
	return result, nil
}

// Logout revokes the presented token's session. Unknown or already-revoked
// tokens are ignored so clients can always discard a session.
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
		if !secretMatches(secret, rt.TokenHash) {
			return nil
		}
		var session model.Session
		if err := tx.Where("id = ?", rt.SessionID).Take(&session).Error; err != nil {
			return fmt.Errorf("load session %s: %w", rt.SessionID, err)
		}
		return revokeSession(tx, &session, model.RevokeReasonLogout, ip, userAgent)
	})
}

type issuedSession struct {
	*Session
	jti string
}

// Refresh tokens are "<token id>.<secret>". Only a SHA-256 of the secret is
// stored; it is 256 random bits, so a slow hash adds nothing.
func issueTokens(tx *gorm.DB, session *model.Session, entityType model.EntityType, emailVerified bool) (*issuedSession, error) {
	access, jti, err := IssueAccessToken(session.EntityID, entityType, emailVerified, session.ID, "")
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
		SessionID: session.ID,
		TokenHash: sum[:],
	}
	if err := tx.Create(&rt).Error; err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	return &issuedSession{
		Session: &Session{
			AccessToken:      access,
			TokenType:        "Bearer",
			ExpiresIn:        int64(AccessTTL.Seconds()),
			RefreshToken:     rt.ID + "." + secret,
			RefreshExpiresAt: session.ExpiresAt,
			SessionID:        session.ID,
		},
		jti: jti,
	}, nil
}

// revokeSession records a session_revoked event whenever it actually revokes,
// so every way a session can end shows up in the audit log.
func revokeSession(tx *gorm.DB, session *model.Session, reason model.RevokeReason, ip, userAgent string) error {
	res := tx.Model(&model.Session{}).
		Where("id = ? AND revoked_at IS NULL", session.ID).
		Updates(map[string]any{"revoked_at": time.Now(), "revoked_reason": reason})
	if res.Error != nil {
		return fmt.Errorf("revoke session %s: %w", session.ID, res.Error)
	}
	if res.RowsAffected == 0 {
		return nil
	}
	return insertEvent(tx, event{
		EntityID: &session.EntityID, SessionID: &session.ID, Kind: model.AuthEventSessionRevoked,
		Reason: &reason, IP: ip, UserAgent: userAgent,
	})
}

func secretMatches(secret string, stored []byte) bool {
	sum := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(sum[:], stored) == 1
}

type event struct {
	EntityID  *string
	SessionID *string
	Kind      model.AuthEventKind
	Method    *model.AuthMethod
	Reason    *model.RevokeReason
	Email     *string
	JTI       *string
	IP        string
	UserAgent string
}

func insertEvent(tx *gorm.DB, e event) error {
	err := tx.Create(&model.AuthEvent{
		ID:        id.New(id.AuthEvent),
		EntityID:  e.EntityID,
		SessionID: e.SessionID,
		Event:     e.Kind,
		Method:    e.Method,
		Reason:    e.Reason,
		Email:     e.Email,
		TokenJTI:  e.JTI,
		IP:        e.IP,
		UserAgent: e.UserAgent,
	}).Error
	if err != nil {
		return fmt.Errorf("record %s event: %w", e.Kind, err)
	}
	return nil
}

// recordEvent is for failure paths, where losing the audit row must not
// change the response.
func recordEvent(tx *gorm.DB, e event) {
	if err := insertEvent(tx, e); err != nil {
		slog.Error("failed to record auth event", "event", e.Kind, "error", err)
	}
}
