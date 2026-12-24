package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/auth/config"
	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/notify"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	VerificationCodeTTL     = 10 * time.Minute
	VerificationResendAfter = 60 * time.Second
	VerificationMaxAttempts = 5
	VerificationMaxPerHour  = 5
	verificationCodeDigits  = 6
)

var (
	ErrAlreadyVerified = errors.New("email address is already verified")
	ErrUsersOnly       = errors.New("only users verify an email address")
	ErrWrongCode       = errors.New("that code is incorrect")
	ErrNoActiveCode    = errors.New("no active code, request a new one")
	ErrTooManyAttempts = errors.New("too many incorrect codes, request a new one")
	ErrSendFailed      = errors.New("could not send the verification email, try again shortly")
)

// RetryError means a code cannot be sent yet.
type RetryError struct {
	After time.Duration
}

func (e *RetryError) Error() string {
	return fmt.Sprintf("wait %d seconds before requesting another code", e.Seconds())
}

func (e *RetryError) Seconds() int {
	return int((e.After + time.Second - 1) / time.Second)
}

//go:embed templates/verification-email.html
var templates embed.FS

var verificationEmail = template.Must(template.ParseFS(templates, "templates/verification-email.html"))

type VerificationSent struct {
	Email       string    `json:"email"`
	ExpiresAt   time.Time `json:"expires_at"`
	ResendAfter time.Time `json:"resend_after"`
}

// SendEmailVerification emails a new code and retires any open one. Sends are
// throttled per entity so the endpoint cannot be used to flood an inbox.
func SendEmailVerification(ctx context.Context, entityID string) (*VerificationSent, error) {
	code, err := newVerificationCode()
	if err != nil {
		return nil, err
	}

	var verification model.EmailVerification
	var rejected error
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "email_verification:"+entityID).Error; err != nil {
			return fmt.Errorf("lock email verification for %s: %w", entityID, err)
		}
		entity, err := loadVerifiable(tx, entityID)
		if err != nil {
			rejected = err
			return nil
		}

		now := time.Now()
		var recent []model.EmailVerification
		if err := tx.Where("entity_id = ? AND created_at > ?", entityID, now.Add(-time.Hour)).
			Order("created_at DESC").Find(&recent).Error; err != nil {
			return fmt.Errorf("load recent codes for %s: %w", entityID, err)
		}
		if len(recent) > 0 {
			if wait := recent[0].CreatedAt.Add(VerificationResendAfter).Sub(now); wait > 0 {
				rejected = &RetryError{After: wait}
				return nil
			}
		}
		if len(recent) >= VerificationMaxPerHour {
			rejected = &RetryError{After: recent[VerificationMaxPerHour-1].CreatedAt.Add(time.Hour).Sub(now)}
			return nil
		}

		if err := tx.Model(&model.EmailVerification{}).
			Where("entity_id = ? AND consumed_at IS NULL", entityID).
			Update("consumed_at", now).Error; err != nil {
			return fmt.Errorf("retire open codes for %s: %w", entityID, err)
		}
		verification = model.EmailVerification{
			ID:        id.New(id.EmailVerification),
			EntityID:  entityID,
			Email:     entity.Email,
			ExpiresAt: now.Add(VerificationCodeTTL).Truncate(time.Second),
			CreatedAt: now,
		}
		verification.CodeHash = hashVerificationCode(verification.ID, code)
		if err := tx.Create(&verification).Error; err != nil {
			return fmt.Errorf("store code for %s: %w", entityID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rejected != nil {
		return nil, rejected
	}

	if err := deliverVerificationCode(ctx, verification.Email, code); err != nil {
		slog.Error("send verification email", "entity_id", entityID, "error", err)
		// A code that never arrived must not count against the resend limits.
		if err := database.DB.Delete(&model.EmailVerification{}, "id = ?", verification.ID).Error; err != nil {
			slog.Error("discard unsent verification code", "id", verification.ID, "error", err)
		}
		return nil, ErrSendFailed
	}
	return &VerificationSent{
		Email:       verification.Email,
		ExpiresAt:   verification.ExpiresAt,
		ResendAfter: verification.CreatedAt.Add(VerificationResendAfter).Truncate(time.Second),
	}, nil
}

// ConfirmEmailVerification checks a code against the newest live one. Each
// wrong guess is counted even though the request fails, so the attempt limit
// holds.
func ConfirmEmailVerification(entityID, code string) error {
	var rejected error
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		entity, err := loadVerifiable(tx, entityID)
		if err != nil {
			rejected = err
			return nil
		}

		var verification model.EmailVerification
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("entity_id = ? AND consumed_at IS NULL AND expires_at > ?", entityID, time.Now()).
			Order("created_at DESC").Take(&verification).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && verification.Email != entity.Email) {
			rejected = ErrNoActiveCode
			return nil
		}
		if err != nil {
			return fmt.Errorf("load code for %s: %w", entityID, err)
		}
		if verification.Attempts >= VerificationMaxAttempts {
			rejected = ErrTooManyAttempts
			return nil
		}
		if err := tx.Model(&verification).Update("attempts", gorm.Expr("attempts + 1")).Error; err != nil {
			return fmt.Errorf("count attempt for %s: %w", entityID, err)
		}
		if subtle.ConstantTimeCompare(hashVerificationCode(verification.ID, code), verification.CodeHash) != 1 {
			rejected = ErrWrongCode
			if verification.Attempts+1 >= VerificationMaxAttempts {
				rejected = ErrTooManyAttempts
			}
			return nil
		}

		now := time.Now()
		if err := tx.Model(&verification).Update("consumed_at", now).Error; err != nil {
			return fmt.Errorf("consume code for %s: %w", entityID, err)
		}
		if err := tx.Model(&model.Entity{}).Where("id = ?", entityID).Update("email_verified_at", now).Error; err != nil {
			return fmt.Errorf("mark %s verified: %w", entityID, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return rejected
}

func loadVerifiable(tx *gorm.DB, entityID string) (*model.Entity, error) {
	var entity model.Entity
	if err := tx.Where("id = ?", entityID).Take(&entity).Error; err != nil {
		return nil, fmt.Errorf("load entity %s: %w", entityID, err)
	}
	switch {
	case entity.Type != model.EntityTypeUser:
		return nil, ErrUsersOnly
	case entity.DisabledAt != nil:
		return nil, ErrDisabled
	case entity.EmailVerifiedAt != nil:
		return nil, ErrAlreadyVerified
	}
	return &entity, nil
}

func deliverVerificationCode(ctx context.Context, email, code string) error {
	minutes := int(VerificationCodeTTL / time.Minute)
	if config.NotifyToken == "" {
		slog.Warn("NOTIFY_TOKEN is not set, logging the verification code instead of emailing it", "email", email, "code", code)
		return nil
	}
	var html bytes.Buffer
	if err := verificationEmail.Execute(&html, map[string]any{
		"Email":   email,
		"Code":    code,
		"Minutes": minutes,
		"LogoURL": strings.TrimSuffix(config.Issuer, "/") + "/mapache.png",
	}); err != nil {
		return fmt.Errorf("render verification email: %w", err)
	}
	return notifier().Send(ctx, notify.Email{
		To:       email,
		Category: "email-verification",
		Subject:  fmt.Sprintf("%s is your Mapache verification code", code),
		Text: fmt.Sprintf("Your Mapache verification code is %s.\n\nIt expires in %d minutes. If you didn't create a Mapache account, you can ignore this email.",
			code, minutes),
		HTML: html.String(),
	})
}

func newVerificationCode() (string, error) {
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(verificationCodeDigits), nil)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", fmt.Errorf("generate verification code: %w", err)
	}
	return fmt.Sprintf("%0*d", verificationCodeDigits, n), nil
}

func hashVerificationCode(verificationID, code string) []byte {
	sum := sha256.Sum256([]byte(verificationID + ":" + code))
	return sum[:]
}

func notifier() notify.Client {
	return notify.Client{URL: config.NotifyServiceURL, Token: config.NotifyToken, SenderID: config.NotifyEmailSenderID}
}
