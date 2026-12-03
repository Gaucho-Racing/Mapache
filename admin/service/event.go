package service

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/model"
)

var EventKinds = []model.AuthEventKind{
	model.AuthEventLoginSucceeded,
	model.AuthEventLoginFailed,
	model.AuthEventRefreshed,
	model.AuthEventSessionRevoked,
}

type EventFilter struct {
	Event     string
	EntityID  string
	SessionID string
	Email     string
}

func ListEvents(ctx context.Context, f EventFilter, page int) ([]model.AuthEvent, bool, error) {
	var rows []model.AuthEvent
	err := database.DB.WithContext(ctx).Raw(`
		SELECT * FROM auth.auth_events
		WHERE (@event = '' OR event = @event)
			AND (@entity = '' OR entity_id = @entity)
			AND (@session = '' OR session_id = @session)
			AND (@email = '' OR email ILIKE '%' || @email || '%')
		ORDER BY created_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("event", f.Event), sql.Named("entity", f.EntityID), sql.Named("session", f.SessionID), sql.Named("email", f.Email),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list events: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}
