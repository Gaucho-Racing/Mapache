package migrate

import (
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/gaucho-racing/mapache/migrator/migrations"
	"github.com/pressly/goose/v3"
)

// NewClickHouse has no session locker: goose only implements one for
// Postgres, so concurrent ClickHouse runs are not guarded.
func NewClickHouse(db *sql.DB, log *slog.Logger) (*goose.Provider, error) {
	provider, err := goose.NewProvider(
		goose.DialectClickHouse,
		db,
		migrations.ClickHouse(),
		goose.WithSlog(log),
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return nil, fmt.Errorf("create clickhouse migration provider: %w", err)
	}
	return provider, nil
}
