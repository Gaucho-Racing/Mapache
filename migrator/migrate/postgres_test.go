package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gaucho-racing/mapache/pkg/dbversion"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/ulid-go"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm/schema"
)

// freshDatabase creates an empty database on the server named by
// TEST_DATABASE_URL so each test starts from version 0, and drops it after.
func freshDatabase(t *testing.T) *sql.DB {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping postgres integration test")
	}
	ctx := context.Background()

	admin, err := sql.Open("pgx", adminURL)
	if err != nil {
		t.Fatalf("open admin connection: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	name := "mapache_test_" + ulid.Make().String()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database %s: %v", name, err)
		}
	})
	return db
}

func newProvider(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	p, err := NewPostgres(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewPostgres: %v", err)
	}
	return p
}

func migrateUp(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	p := newProvider(t, db)
	if _, err := p.Up(context.Background()); err != nil {
		t.Fatalf("up: %v", err)
	}
	return p
}

func latestVersion(t *testing.T, p *goose.Provider) int64 {
	t.Helper()
	sources := p.ListSources()
	if len(sources) == 0 {
		t.Fatal("no migrations found")
	}
	return sources[len(sources)-1].Version
}

func TestMigrationsRoundTrip(t *testing.T) {
	db := freshDatabase(t)
	ctx := context.Background()
	p := migrateUp(t, db)

	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up after full rollback: %v", err)
	}
}

func TestDBVersionTracksMigrator(t *testing.T) {
	db := freshDatabase(t)
	ctx := context.Background()

	var behind *dbversion.BehindError
	if err := dbversion.Require(ctx, db, 1); !errors.As(err, &behind) || behind.Current != 0 {
		t.Fatalf("Require before any migration = %v, want BehindError at version 0", err)
	}

	p := migrateUp(t, db)
	latest := latestVersion(t, p)

	got, err := dbversion.Current(ctx, db)
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if got != latest {
		t.Fatalf("Current = %d, want %d", got, latest)
	}
	if err := dbversion.Require(ctx, db, latest); err != nil {
		t.Fatalf("Require(%d) after up: %v", latest, err)
	}
	if err := dbversion.Require(ctx, db, latest+1); !errors.As(err, &behind) {
		t.Fatalf("Require(%d) = %v, want BehindError", latest+1, err)
	}
}

// TestModelsMatchSchema fails when a pkg/model struct and the migrated tables
// disagree, e.g. a field was added without a migration or vice versa.
func TestModelsMatchSchema(t *testing.T) {
	db := freshDatabase(t)
	migrateUp(t, db)
	ctx := context.Background()
	cache := &sync.Map{}

	for _, m := range model.All() {
		name := reflect.TypeOf(m).Elem().Name()
		s, err := schema.Parse(m, cache, schema.NamingStrategy{})
		if err != nil {
			t.Fatalf("%s: parse gorm schema: %v", name, err)
		}
		tableSchema, table, ok := strings.Cut(s.Table, ".")
		if !ok {
			t.Fatalf("%s: table %q is not schema-qualified", name, s.Table)
		}

		dbColumns, err := columns(ctx, db, tableSchema, table)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(dbColumns) == 0 {
			t.Errorf("%s: table %s does not exist", name, s.Table)
			continue
		}

		var modelColumns []string
		for _, f := range s.Fields {
			if f.DBName != "" {
				modelColumns = append(modelColumns, f.DBName)
			}
		}
		for _, c := range modelColumns {
			if !slices.Contains(dbColumns, c) {
				t.Errorf("%s: field column %q missing from %s; add a migration", name, c, s.Table)
			}
		}
		for _, c := range dbColumns {
			if !slices.Contains(modelColumns, c) {
				t.Errorf("%s: %s.%s has no field on the model", name, s.Table, c)
			}
		}
	}
}

func columns(ctx context.Context, db *sql.DB, tableSchema, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT column_name FROM information_schema.columns WHERE table_schema = $1 AND table_name = $2`,
		tableSchema, table)
	if err != nil {
		return nil, fmt.Errorf("list columns of %s.%s: %w", tableSchema, table, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func TestEntityConstraints(t *testing.T) {
	db := freshDatabase(t)
	migrateUp(t, db)
	ctx := context.Background()

	userID := id.New(id.Entity)
	saID := id.New(id.Entity)
	mustExec(t, db, `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'Driver@GauchoRacing.com'), ($2, 'service_account', $3)`,
		userID, saID, saID+"@service-accounts.mapache.racing")
	mustExec(t, db, `INSERT INTO auth.password_credentials (entity_id, hash) VALUES ($1, 'x')`, userID)

	rejected := []struct {
		name  string
		query string
		args  []any
	}{
		{"entity id must have the entity prefix", `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'a@example.com')`, []any{id.New(id.Session)}},
		{"entity type must be known", `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'robot', 'b@example.com')`, []any{id.New(id.Entity)}},
		{"entity needs an email", `INSERT INTO auth.entities (id, type) VALUES ($1, 'user')`, []any{id.New(id.Entity)}},
		{"email is unique ignoring case", `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'driver@gauchoracing.com')`, []any{id.New(id.Entity)}},
		{"password credential must reference an existing entity", `INSERT INTO auth.password_credentials (entity_id, hash) VALUES ($1, 'x')`, []any{id.New(id.Entity)}},
		{"service accounts cannot have a password", `INSERT INTO auth.password_credentials (entity_id, hash) VALUES ($1, 'x')`, []any{saID}},
		{"service accounts cannot claim the user type", `INSERT INTO auth.password_credentials (entity_id, entity_type, hash) VALUES ($1, 'service_account', 'x')`, []any{saID}},
		{"session id must have the session prefix", `INSERT INTO auth.sessions (id, entity_id, ip, expires_at) VALUES ($1, $2, '127.0.0.1', now())`, []any{id.New(id.RefreshToken), saID}},
		{"refresh token must belong to a session", `INSERT INTO auth.refresh_tokens (id, session_id, token_hash) VALUES ($1, $2, '\x00')`, []any{id.New(id.RefreshToken), id.New(id.Session)}},
		{"auth event kind must be known", `INSERT INTO auth.auth_events (id, event, method, ip) VALUES ($1, 'teleported', 'password', '127.0.0.1')`, []any{id.New(id.AuthEvent)}},
		{"login events need a method", `INSERT INTO auth.auth_events (id, event, ip) VALUES ($1, 'login_succeeded', '127.0.0.1')`, []any{id.New(id.AuthEvent)}},
		{"revocations need a reason", `INSERT INTO auth.auth_events (id, event, ip) VALUES ($1, 'session_revoked', '127.0.0.1')`, []any{id.New(id.AuthEvent)}},
		{"only revocations have a reason", `INSERT INTO auth.auth_events (id, event, reason, ip) VALUES ($1, 'refreshed', 'admin', '127.0.0.1')`, []any{id.New(id.AuthEvent)}},
	}
	for _, tc := range rejected {
		if _, err := db.ExecContext(ctx, tc.query, tc.args...); err == nil {
			t.Errorf("%s: insert succeeded, want constraint violation", tc.name)
		}
	}

	mustExec(t, db, `DELETE FROM auth.entities WHERE id = $1`, userID)
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM auth.password_credentials WHERE entity_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("deleting the entity left %d password credential(s), want cascade", n)
	}
}

func TestCoreConstraints(t *testing.T) {
	db := freshDatabase(t)
	migrateUp(t, db)
	ctx := context.Background()

	userID := id.New(id.Entity)
	otherUserID := id.New(id.Entity)
	saID := id.New(id.Entity)
	orgID := id.New(id.Organization)
	otherOrgID := id.New(id.Organization)
	mustExec(t, db, `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'owner@example.com'), ($2, 'user', 'other@example.com'), ($3, 'service_account', 'sa@example.com')`,
		userID, otherUserID, saID)
	mustExec(t, db, `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, 'Alex', 'Rivera')`, userID)
	mustExec(t, db, `INSERT INTO core.organizations (id, slug, name, created_by) VALUES ($1, 'gaucho-racing', 'Gaucho Racing', $3), ($2, 'sandbox', 'Sandbox', $3)`,
		orgID, otherOrgID, userID)
	mustExec(t, db, `INSERT INTO core.memberships (org_id, entity_id, entity_type, role) VALUES ($1, $2, 'user', 'owner'), ($1, $3, 'service_account', 'member')`,
		orgID, userID, saID)
	mustExec(t, db, `INSERT INTO core.invites (id, org_id, email, role, token_hash, invited_by, expires_at) VALUES ($1, $2, 'New@Example.com', 'member', '\x01', $3, now() + interval '7 days')`,
		id.New(id.Invite), orgID, userID)

	rejected := []struct {
		name  string
		query string
		args  []any
	}{
		{"profile must belong to an existing entity", `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, 'A', 'B')`, []any{id.New(id.Entity)}},
		{"service accounts cannot have a profile", `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, 'A', 'B')`, []any{saID}},
		{"profile names cannot be blank", `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, '  ', 'B')`, []any{otherUserID}},
		{"organization id must have the org prefix", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'prefix-test', 'X')`, []any{id.New(id.Entity)}},
		{"slug is unique ignoring case", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'Gaucho-Racing', 'X')`, []any{id.New(id.Organization)}},
		{"slug must be lowercase words joined by hyphens", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'bad_slug', 'X')`, []any{id.New(id.Organization)}},
		{"slug has a minimum length", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'ab', 'X')`, []any{id.New(id.Organization)}},
		{"membership role must be known", `INSERT INTO core.memberships (org_id, entity_id, entity_type, role) VALUES ($1, $2, 'user', 'driver')`, []any{orgID, otherUserID}},
		{"membership entity type must match the entity", `INSERT INTO core.memberships (org_id, entity_id, entity_type, role) VALUES ($1, $2, 'service_account', 'member')`, []any{orgID, otherUserID}},
		{"an entity is a member of an organization once", `INSERT INTO core.memberships (org_id, entity_id, entity_type, role) VALUES ($1, $2, 'user', 'admin')`, []any{orgID, userID}},
		{"service accounts belong to a single organization", `INSERT INTO core.memberships (org_id, entity_id, entity_type, role) VALUES ($1, $2, 'service_account', 'member')`, []any{otherOrgID, saID}},
		{"service accounts cannot be owners", `UPDATE core.memberships SET role = 'owner' WHERE entity_id = $1`, []any{saID}},
		{"invite id must have the invite prefix", `INSERT INTO core.invites (id, org_id, email, role, token_hash, expires_at) VALUES ($1, $2, 'x@example.com', 'member', '\x02', now())`, []any{id.New(id.Entity), orgID}},
		{"invites cannot grant ownership", `INSERT INTO core.invites (id, org_id, email, role, token_hash, expires_at) VALUES ($1, $2, 'x@example.com', 'owner', '\x03', now())`, []any{id.New(id.Invite), orgID}},
		{"one pending invite per email ignoring case", `INSERT INTO core.invites (id, org_id, email, role, token_hash, expires_at) VALUES ($1, $2, 'new@example.com', 'viewer', '\x04', now())`, []any{id.New(id.Invite), orgID}},
		{"invite tokens are unique", `INSERT INTO core.invites (id, org_id, email, role, token_hash, expires_at) VALUES ($1, $2, 'y@example.com', 'member', '\x01', now())`, []any{id.New(id.Invite), otherOrgID}},
		{"an invite is not both accepted and revoked", `UPDATE core.invites SET accepted_at = now(), revoked_at = now() WHERE org_id = $1`, []any{orgID}},
		{"accepted_by needs accepted_at", `UPDATE core.invites SET accepted_by = $1 WHERE org_id = $2`, []any{otherUserID, orgID}},
	}
	for _, tc := range rejected {
		if _, err := db.ExecContext(ctx, tc.query, tc.args...); err == nil {
			t.Errorf("%s: statement succeeded, want constraint violation", tc.name)
		}
	}

	mustExec(t, db, `UPDATE core.invites SET revoked_at = now() WHERE org_id = $1`, orgID)
	mustExec(t, db, `INSERT INTO core.invites (id, org_id, email, role, token_hash, expires_at) VALUES ($1, $2, 'new@example.com', 'viewer', '\x05', now())`,
		id.New(id.Invite), orgID)

	mustExec(t, db, `DELETE FROM auth.entities WHERE id = $1`, userID)
	var profiles, memberships int
	var createdBy sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM core.users WHERE entity_id = $1), (SELECT count(*) FROM core.memberships WHERE entity_id = $1), (SELECT created_by FROM core.organizations WHERE id = $2)`,
		userID, orgID).Scan(&profiles, &memberships, &createdBy); err != nil {
		t.Fatal(err)
	}
	if profiles != 0 || memberships != 0 {
		t.Errorf("deleting the entity left %d profile(s) and %d membership(s), want cascade", profiles, memberships)
	}
	if createdBy.Valid {
		t.Errorf("organization created_by = %q after deleting its creator, want NULL", createdBy.String)
	}

	mustExec(t, db, `DELETE FROM core.organizations WHERE id = $1`, orgID)
	var orphans int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM core.memberships WHERE org_id = $1) + (SELECT count(*) FROM core.invites WHERE org_id = $1)`, orgID).Scan(&orphans); err != nil {
		t.Fatal(err)
	}
	if orphans != 0 {
		t.Errorf("deleting the organization left %d membership(s) and invite(s), want cascade", orphans)
	}
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
