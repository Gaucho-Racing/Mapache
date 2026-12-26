package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/sessions/signals"
	"gorm.io/gorm"
)

var (
	ErrNotFound  = errors.New("session not found")
	ErrArchived  = errors.New("this vehicle is archived")
	ErrDismissed = errors.New("this session was removed")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }

// Deps are the clients the service shares with the job handlers.
type Deps struct {
	DB      *gorm.DB
	Signals *signals.Client
	Jobs    *queue.Client
}

// lockVehicle serializes inference and edits on one vehicle for the rest of
// the transaction.
func lockVehicle(tx *gorm.DB, vehicleID string) error {
	if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "sessions:"+vehicleID).Error; err != nil {
		return fmt.Errorf("lock vehicle: %w", err)
	}
	return nil
}

func (d Deps) tx(ctx context.Context, vehicleID string, f func(tx *gorm.DB) error) error {
	return d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockVehicle(tx, vehicleID); err != nil {
			return err
		}
		return f(tx)
	})
}
