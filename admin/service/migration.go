package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/migrator/migrate"
	"github.com/gaucho-racing/mapache/migrator/migrations"
	"github.com/pressly/goose/v3"
)

type MigrationAction string

const (
	MigrateUp   MigrationAction = "up"
	MigrateUpTo MigrationAction = "up-to"
	MigrateDown MigrationAction = "down"
)

var (
	ErrInvalidMigration = errors.New("invalid migration request")
	ErrSchemaChanged    = errors.New("the schema version changed since this plan was previewed; review the new plan and run it again")
	ErrNotConfigured    = errors.New("not configured")
	ErrMigrationRunning = errors.New("another migration is already running against this database; wait for it to finish and try again")
)

type Database struct {
	Key      string
	Label    string
	files    func() fs.FS
	provider func() (*goose.Provider, error)
	// running serializes runs from this admin process. Postgres also takes
	// goose's advisory lock; ClickHouse has no lock, so this is its only guard.
	running sync.Mutex
}

var (
	Postgres   = &Database{Key: "postgres", Label: "Postgres", files: migrations.Postgres, provider: postgresMigrator}
	ClickHouse = &Database{Key: "clickhouse", Label: "ClickHouse", files: migrations.ClickHouse, provider: clickHouseMigrator}
	Databases  = []*Database{Postgres, ClickHouse}
)

type Migration struct {
	Version   int64
	File      string
	Applied   bool
	AppliedAt *time.Time
	UpSQL     string
	DownSQL   string
}

type MigrationStatus struct {
	Current    int64
	Latest     int64
	Pending    int
	Migrations []Migration
}

type MigrationStep struct {
	Migration
	Direction string
	SQL       string
}

type MigrationPlan struct {
	Action MigrationAction
	Target int64
	From   int64
	Steps  []MigrationStep
}

type MigrationResult struct {
	Version   int64
	File      string
	Direction string
	Duration  time.Duration
	Error     string
}

// Providers are never closed: goose's Close would close the pool the rest of
// admin shares.
func postgresMigrator() (*goose.Provider, error) {
	sqlDB, err := database.DB.DB()
	if err != nil {
		return nil, err
	}
	return migrate.NewPostgres(sqlDB, slog.Default())
}

func clickHouseMigrator() (*goose.Provider, error) {
	if database.CH == nil {
		return nil, ErrNotConfigured
	}
	return migrate.NewClickHouse(database.CH, slog.Default())
}

func GetMigrationStatus(ctx context.Context, db *Database) (*MigrationStatus, error) {
	provider, err := db.provider()
	if err != nil {
		return nil, err
	}
	statuses, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("read migration status: %w", err)
	}
	status := &MigrationStatus{Migrations: make([]Migration, 0, len(statuses))}
	for _, s := range statuses {
		m := Migration{Version: s.Source.Version, File: s.Source.Path, Applied: s.State == goose.StateApplied}
		if m.Applied {
			appliedAt := s.AppliedAt
			m.AppliedAt = &appliedAt
			status.Current = max(status.Current, m.Version)
		} else {
			status.Pending++
		}
		if m.UpSQL, m.DownSQL, err = migrationSQL(db, m.File); err != nil {
			return nil, err
		}
		status.Latest = max(status.Latest, m.Version)
		status.Migrations = append(status.Migrations, m)
	}
	return status, nil
}

func GetMigration(ctx context.Context, db *Database, version int64) (*Migration, error) {
	status, err := GetMigrationStatus(ctx, db)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(status.Migrations, func(m Migration) bool { return m.Version == version })
	if i < 0 {
		return nil, ErrNotFound
	}
	return &status.Migrations[i], nil
}

func PlanMigrations(ctx context.Context, db *Database, action MigrationAction, target int64) (*MigrationPlan, error) {
	status, err := GetMigrationStatus(ctx, db)
	if err != nil {
		return nil, err
	}
	plan := &MigrationPlan{Action: action, Target: target, From: status.Current}
	switch action {
	case MigrateUp, MigrateUpTo:
		if action == MigrateUpTo && !slices.ContainsFunc(status.Migrations, func(m Migration) bool { return m.Version == target }) {
			return nil, fmt.Errorf("%w: there is no migration %d", ErrInvalidMigration, target)
		}
		for _, m := range status.Migrations {
			if !m.Applied && (action == MigrateUp || m.Version <= target) {
				plan.Steps = append(plan.Steps, MigrationStep{Migration: m, Direction: "up", SQL: m.UpSQL})
			}
		}
	case MigrateDown:
		for _, m := range slices.Backward(status.Migrations) {
			if m.Applied {
				plan.Steps = append(plan.Steps, MigrationStep{Migration: m, Direction: "down", SQL: m.DownSQL})
				break
			}
		}
	default:
		return nil, fmt.Errorf("%w: unknown action %q", ErrInvalidMigration, action)
	}
	return plan, nil
}

// RunMigrations refuses to run when the schema has moved past from, so what
// runs is always what the operator previewed.
func RunMigrations(ctx context.Context, db *Database, action MigrationAction, target, from int64) ([]MigrationResult, error) {
	if !db.running.TryLock() {
		return nil, ErrMigrationRunning
	}
	defer db.running.Unlock()
	plan, err := PlanMigrations(ctx, db, action, target)
	if err != nil {
		return nil, err
	}
	if plan.From != from {
		return nil, ErrSchemaChanged
	}
	provider, err := db.provider()
	if err != nil {
		return nil, err
	}

	var results []*goose.MigrationResult
	switch action {
	case MigrateUp:
		results, err = provider.Up(ctx)
	case MigrateUpTo:
		results, err = provider.UpTo(ctx, target)
	case MigrateDown:
		var result *goose.MigrationResult
		if result, err = provider.Down(ctx); result != nil {
			results = append(results, result)
		}
		if errors.Is(err, goose.ErrNoNextVersion) {
			err = nil
		}
	}

	var partial *goose.PartialError
	if errors.As(err, &partial) {
		results = append(partial.Applied, partial.Failed)
		err = fmt.Errorf("migration %d failed: %w", partial.Failed.Source.Version, partial.Err)
	}
	out := make([]MigrationResult, 0, len(results))
	for _, r := range results {
		res := MigrationResult{Version: r.Source.Version, File: r.Source.Path, Direction: r.Direction, Duration: r.Duration.Round(100 * time.Microsecond)}
		if r.Error != nil {
			res.Error = r.Error.Error()
		}
		out = append(out, res)
	}
	slog.Info("ran migrations from admin", "database", db.Key, "action", action, "target", target, "from", from, "results", len(out), "error", err)
	return out, err
}

func migrationSQL(db *Database, file string) (up, down string, err error) {
	raw, err := fs.ReadFile(db.files(), file)
	if err != nil {
		return "", "", fmt.Errorf("read migration %s: %w", file, err)
	}
	var sections [2]strings.Builder
	current := -1
	for line := range strings.Lines(string(raw)) {
		switch strings.TrimSpace(line) {
		case "-- +goose Up":
			current = 0
			continue
		case "-- +goose Down":
			current = 1
			continue
		}
		if current >= 0 {
			sections[current].WriteString(line)
		}
	}
	return strings.TrimSpace(sections[0].String()), strings.TrimSpace(sections[1].String()), nil
}
