package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/pkg/apikey"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

var ErrInvalidAPIKey = errors.New("invalid api key")

var apiKeyMethod = model.AuthMethodAPIKey

// Token is an OAuth 2.0 token response without a refresh token: API key
// holders exchange the key again when the access token expires.
type Token struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

type apiKeyRow struct {
	ID         string
	EntityID   string
	EntityType model.EntityType
	TokenHash  []byte
	ExpiresAt  *time.Time
	RevokedAt  *time.Time
	DisabledAt *time.Time
}

// findAPIKey returns ErrInvalidAPIKey for unknown, revoked and expired keys and
// ErrDisabled for keys of disabled entities, recording a failure event when record is set.
func findAPIKey(raw, ip, userAgent string, record bool) (*apiKeyRow, error) {
	fail := func(e event) {
		if record {
			recordEvent(database.DB, e)
		}
	}
	keyID, secret, ok := apikey.Parse(raw)
	if !ok {
		fail(event{Kind: model.AuthEventLoginFailed, Method: &apiKeyMethod, IP: ip, UserAgent: userAgent})
		return nil, ErrInvalidAPIKey
	}
	var row apiKeyRow
	err := database.DB.Raw(`
		SELECT k.id, k.entity_id, k.entity_type, k.token_hash, k.expires_at, k.revoked_at, e.disabled_at
		FROM auth.api_keys k
		JOIN auth.entities e ON e.id = k.entity_id
		WHERE k.id = ?`, keyID).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("look up api key: %w", err)
	}
	if row.ID == "" || !apikey.Matches(secret, row.TokenHash) {
		fail(event{Kind: model.AuthEventLoginFailed, Method: &apiKeyMethod, IP: ip, UserAgent: userAgent})
		return nil, ErrInvalidAPIKey
	}
	failed := event{EntityID: &row.EntityID, Kind: model.AuthEventLoginFailed, Method: &apiKeyMethod, IP: ip, UserAgent: userAgent}
	if row.RevokedAt != nil || (row.ExpiresAt != nil && !time.Now().Before(*row.ExpiresAt)) {
		fail(failed)
		return nil, ErrInvalidAPIKey
	}
	if row.DisabledAt != nil {
		fail(failed)
		return nil, ErrDisabled
	}
	return &row, nil
}

func ExchangeAPIKey(raw, ip, userAgent string) (*Token, error) {
	row, err := findAPIKey(raw, ip, userAgent, true)
	if err != nil {
		return nil, err
	}

	access, jti, err := IssueAccessToken(row.EntityID, row.EntityType, false, "", row.ID)
	if err != nil {
		return nil, err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE auth.api_keys SET last_used_at = now() WHERE id = ?`, row.ID).Error; err != nil {
			return fmt.Errorf("touch api key %s: %w", row.ID, err)
		}
		return insertEvent(tx, event{
			EntityID: &row.EntityID, Kind: model.AuthEventLoginSucceeded, Method: &apiKeyMethod,
			JTI: &jti, IP: ip, UserAgent: userAgent,
		})
	})
	if err != nil {
		return nil, err
	}
	return &Token{AccessToken: access, TokenType: "Bearer", ExpiresIn: int64(AccessTTL.Seconds())}, nil
}

type KeyIdentity struct {
	KeyID      string           `json:"key_id"`
	EntityID   string           `json:"entity_id"`
	EntityType model.EntityType `json:"entity_type"`
}

// IntrospectAPIKey checks a key presented directly to another service. It
// records no auth events, since callers cache the answer and a miss is not a
// login, and it touches last_used_at at most once a minute.
func IntrospectAPIKey(raw string) (*KeyIdentity, error) {
	row, err := findAPIKey(raw, "", "", false)
	if err != nil {
		return nil, err
	}
	err = database.DB.Exec(`
		UPDATE auth.api_keys SET last_used_at = now()
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, row.ID).Error
	if err != nil {
		return nil, fmt.Errorf("touch api key %s: %w", row.ID, err)
	}
	return &KeyIdentity{KeyID: row.ID, EntityID: row.EntityID, EntityType: row.EntityType}, nil
}
