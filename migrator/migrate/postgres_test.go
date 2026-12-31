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
	ownerRole := id.New(id.Role)
	engineerRole := id.New(id.Role)
	otherOrgRole := id.New(id.Role)
	inviteID := id.New(id.Invite)
	mustExec(t, db, `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'owner@example.com'), ($2, 'user', 'other@example.com'), ($3, 'service_account', 'sa@example.com')`,
		userID, otherUserID, saID)
	mustExec(t, db, `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, 'Alex', 'Rivera')`, userID)
	mustExec(t, db, `INSERT INTO core.organizations (id, slug, name, created_by) VALUES ($1, 'gaucho-racing', 'Gaucho Racing', $3), ($2, 'sandbox', 'Sandbox', $3)`,
		orgID, otherOrgID, userID)
	mustExec(t, db, `INSERT INTO core.roles (id, org_id, name, system) VALUES ($1, $2, 'Owner', true), ($3, $2, 'Powertrain', false), ($4, $5, 'Owner', true)`,
		ownerRole, orgID, engineerRole, otherOrgRole, otherOrgID)
	mustExec(t, db, `INSERT INTO core.role_permissions (role_id, permission) VALUES ($1, 'vehicles.write'), ($1, 'sessions.read')`, engineerRole)
	mustExec(t, db, `INSERT INTO core.memberships (org_id, entity_id, entity_type) VALUES ($1, $2, 'user'), ($1, $3, 'service_account')`,
		orgID, userID, saID)
	mustExec(t, db, `INSERT INTO core.membership_roles (org_id, entity_id, role_id) VALUES ($1, $2, $3), ($1, $2, $4), ($1, $5, $4)`,
		orgID, userID, ownerRole, engineerRole, saID)
	mustExec(t, db, `INSERT INTO core.invites (id, org_id, email, invited_by, expires_at) VALUES ($1, $2, 'New@Example.com', $3, now() + interval '7 days')`,
		inviteID, orgID, userID)
	mustExec(t, db, `INSERT INTO core.invite_roles (org_id, invite_id, role_id) VALUES ($1, $2, $3)`, orgID, inviteID, engineerRole)
	codeID := id.New(id.InviteCode)
	mustExec(t, db, `INSERT INTO core.invite_codes (id, org_id, code, created_by, max_uses, uses) VALUES ($1, $2, 'ABCD-EFGH-JKMN', $3, 2, 1)`,
		codeID, orgID, userID)
	mustExec(t, db, `INSERT INTO core.invite_code_roles (org_id, code_id, role_id) VALUES ($1, $2, $3)`, orgID, codeID, engineerRole)
	mustExec(t, db, `INSERT INTO core.invite_code_redemptions (code_id, entity_id) VALUES ($1, $2)`, codeID, otherUserID)

	rejected := []struct {
		name  string
		query string
		args  []any
	}{
		{"profile must belong to an existing entity", `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, 'A', 'B')`, []any{id.New(id.Entity)}},
		{"profile names cannot be blank", `INSERT INTO core.users (entity_id, first_name, last_name) VALUES ($1, '  ', 'B')`, []any{otherUserID}},
		{"organization id must have the org prefix", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'prefix-test', 'X')`, []any{id.New(id.Entity)}},
		{"slug is unique ignoring case", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'Gaucho-Racing', 'X')`, []any{id.New(id.Organization)}},
		{"slug must be lowercase words joined by hyphens", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'bad_slug', 'X')`, []any{id.New(id.Organization)}},
		{"slug has a minimum length", `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'ab', 'X')`, []any{id.New(id.Organization)}},
		{"role id must have the role prefix", `INSERT INTO core.roles (id, org_id, name) VALUES ($1, $2, 'Prefix')`, []any{id.New(id.Entity), orgID}},
		{"role names are unique per organization ignoring case", `INSERT INTO core.roles (id, org_id, name) VALUES ($1, $2, 'powertrain')`, []any{id.New(id.Role), orgID}},
		{"an organization has one system role", `INSERT INTO core.roles (id, org_id, name, system) VALUES ($1, $2, 'Super', true)`, []any{id.New(id.Role), orgID}},
		{"a role lists a permission once", `INSERT INTO core.role_permissions (role_id, permission) VALUES ($1, 'vehicles.write')`, []any{engineerRole}},
		{"membership entity type must match the entity", `INSERT INTO core.memberships (org_id, entity_id, entity_type) VALUES ($1, $2, 'service_account')`, []any{orgID, otherUserID}},
		{"an entity is a member of an organization once", `INSERT INTO core.memberships (org_id, entity_id, entity_type) VALUES ($1, $2, 'user')`, []any{orgID, userID}},
		{"service accounts belong to a single organization", `INSERT INTO core.memberships (org_id, entity_id, entity_type) VALUES ($1, $2, 'service_account')`, []any{otherOrgID, saID}},
		{"roles are assigned to members only", `INSERT INTO core.membership_roles (org_id, entity_id, role_id) VALUES ($1, $2, $3)`, []any{orgID, otherUserID, engineerRole}},
		{"members cannot hold another organization's role", `INSERT INTO core.membership_roles (org_id, entity_id, role_id) VALUES ($1, $2, $3)`, []any{orgID, userID, otherOrgRole}},
		{"invite id must have the invite prefix", `INSERT INTO core.invites (id, org_id, email, expires_at) VALUES ($1, $2, 'x@example.com', now())`, []any{id.New(id.Entity), orgID}},
		{"one pending invite per email ignoring case", `INSERT INTO core.invites (id, org_id, email, expires_at) VALUES ($1, $2, 'new@example.com', now())`, []any{id.New(id.Invite), orgID}},
		{"invites cannot grant another organization's role", `INSERT INTO core.invite_roles (org_id, invite_id, role_id) VALUES ($1, $2, $3)`, []any{orgID, inviteID, otherOrgRole}},
		{"invite roles must match the invite's organization", `INSERT INTO core.invite_roles (org_id, invite_id, role_id) VALUES ($1, $2, $3)`, []any{otherOrgID, inviteID, otherOrgRole}},
		{"an invite is not both accepted and revoked", `UPDATE core.invites SET accepted_at = now(), revoked_at = now() WHERE id = $1`, []any{inviteID}},
		{"an invite is not both accepted and declined", `UPDATE core.invites SET accepted_at = now(), declined_at = now() WHERE id = $1`, []any{inviteID}},
		{"invite code id must have the invite code prefix", `INSERT INTO core.invite_codes (id, org_id, code) VALUES ($1, $2, 'ABCD-EFGH-JKMP')`, []any{id.New(id.Invite), orgID}},
		{"invite codes are unique", `INSERT INTO core.invite_codes (id, org_id, code) VALUES ($1, $2, 'ABCD-EFGH-JKMN')`, []any{id.New(id.InviteCode), otherOrgID}},
		{"invite codes use the unambiguous alphabet", `INSERT INTO core.invite_codes (id, org_id, code) VALUES ($1, $2, 'ABCD-EFGH-JK01')`, []any{id.New(id.InviteCode), orgID}},
		{"invite codes are grouped", `INSERT INTO core.invite_codes (id, org_id, code) VALUES ($1, $2, 'ABCDEFGHJKMN')`, []any{id.New(id.InviteCode), orgID}},
		{"invite code uses stay within max_uses", `UPDATE core.invite_codes SET uses = 3 WHERE id = $1`, []any{codeID}},
		{"invite code max_uses is positive", `UPDATE core.invite_codes SET max_uses = 0, uses = 0 WHERE id = $1`, []any{codeID}},
		{"invite codes cannot grant another organization's role", `INSERT INTO core.invite_code_roles (org_id, code_id, role_id) VALUES ($1, $2, $3)`, []any{orgID, codeID, otherOrgRole}},
		{"a user redeems a code once", `INSERT INTO core.invite_code_redemptions (code_id, entity_id) VALUES ($1, $2)`, []any{codeID, otherUserID}},
		{"accepted_by needs accepted_at", `UPDATE core.invites SET accepted_by = $1 WHERE id = $2`, []any{otherUserID, inviteID}},
	}
	for _, tc := range rejected {
		if _, err := db.ExecContext(ctx, tc.query, tc.args...); err == nil {
			t.Errorf("%s: statement succeeded, want constraint violation", tc.name)
		}
	}

	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	mustExec(t, db, `UPDATE core.invites SET revoked_at = now() WHERE id = $1`, inviteID)
	mustExec(t, db, `INSERT INTO core.invites (id, org_id, email, expires_at) VALUES ($1, $2, 'new@example.com', now())`,
		id.New(id.Invite), orgID)

	mustExec(t, db, `DELETE FROM core.roles WHERE id = $1`, engineerRole)
	if n := count(`SELECT (SELECT count(*) FROM core.role_permissions WHERE role_id = $1) + (SELECT count(*) FROM core.membership_roles WHERE role_id = $1) + (SELECT count(*) FROM core.invite_roles WHERE role_id = $1) + (SELECT count(*) FROM core.invite_code_roles WHERE role_id = $1)`, engineerRole); n != 0 {
		t.Errorf("deleting a role left %d permission(s) and assignment(s), want cascade", n)
	}

	mustExec(t, db, `DELETE FROM core.memberships WHERE entity_id = $1`, saID)
	if n := count(`SELECT count(*) FROM core.membership_roles WHERE entity_id = $1`, saID); n != 0 {
		t.Errorf("removing a member left %d role assignment(s), want cascade", n)
	}

	mustExec(t, db, `DELETE FROM auth.entities WHERE id = $1`, userID)
	if n := count(`SELECT (SELECT count(*) FROM core.users WHERE entity_id = $1) + (SELECT count(*) FROM core.memberships WHERE entity_id = $1)`, userID); n != 0 {
		t.Errorf("deleting the entity left %d profile(s) and membership(s), want cascade", n)
	}
	var createdBy sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT created_by FROM core.organizations WHERE id = $1`, orgID).Scan(&createdBy); err != nil {
		t.Fatal(err)
	}
	if createdBy.Valid {
		t.Errorf("organization created_by = %q after deleting its creator, want NULL", createdBy.String)
	}

	mustExec(t, db, `DELETE FROM core.organizations WHERE id = $1`, orgID)
	if n := count(`SELECT (SELECT count(*) FROM core.roles WHERE org_id = $1) + (SELECT count(*) FROM core.memberships WHERE org_id = $1) + (SELECT count(*) FROM core.invites WHERE org_id = $1) + (SELECT count(*) FROM core.invite_codes WHERE org_id = $1)`, orgID); n != 0 {
		t.Errorf("deleting the organization left %d role(s), membership(s) and invite(s), want cascade", n)
	}
}

func TestDeviceConstraints(t *testing.T) {
	db := freshDatabase(t)
	migrateUp(t, db)
	ctx := context.Background()

	userID := id.New(id.Entity)
	saID := id.New(id.Entity)
	phoneID := id.New(id.Entity)
	tcmID := id.New(id.Entity)
	spareID := id.New(id.Entity)
	otherPhoneID := id.New(id.Entity)
	orgID := id.New(id.Organization)
	otherOrgID := id.New(id.Organization)
	vehicleID := id.New(id.Vehicle)
	otherVehicleID := id.New(id.Vehicle)
	phoneKey := id.New(id.APIKey)
	spareKey := id.New(id.APIKey)
	mustExec(t, db, `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'owner@example.com'), ($2, 'service_account', 'sa@example.com'), ($3, 'device', 'phone@example.com'), ($4, 'device', 'tcm@example.com'), ($5, 'device', 'spare@example.com'), ($6, 'device', 'other@example.com')`,
		userID, saID, phoneID, tcmID, spareID, otherPhoneID)
	mustExec(t, db, `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'gaucho-racing', 'Gaucho Racing'), ($2, 'sandbox', 'Sandbox')`, orgID, otherOrgID)
	mustExec(t, db, `INSERT INTO core.vehicles (id, org_id, slug, name) VALUES ($1, $2, 'gr26', 'GR26'), ($3, $4, 'gr26', 'GR26')`, vehicleID, orgID, otherVehicleID, otherOrgID)
	mustExec(t, db, `INSERT INTO core.devices (entity_id, org_id, kind, name, hardware_id) VALUES ($1, $2, 'mobile', 'Phone', 'ios:AAA'), ($3, $2, 'tcm', 'TCM', NULL), ($4, $2, 'mobile', 'Spare', NULL)`, phoneID, orgID, tcmID, spareID)
	mustExec(t, db, `INSERT INTO auth.api_keys (id, entity_id, entity_type, token_hash) VALUES ($1, $2, 'device', '\x01'), ($3, $2, 'device', '\x02'), ($4, $5, 'service_account', '\x03')`,
		phoneKey, phoneID, spareKey, id.New(id.APIKey), saID)
	mustExec(t, db, `INSERT INTO core.device_vehicles (org_id, device_id, vehicle_id, api_key_id) VALUES ($1, $2, $3, $4)`, orgID, phoneID, vehicleID, phoneKey)

	rejected := []struct {
		name  string
		query string
		args  []any
	}{
		{"api key id must have the key prefix", `INSERT INTO auth.api_keys (id, entity_id, entity_type, token_hash) VALUES ($1, $2, 'device', '\x04')`, []any{id.New(id.Entity), phoneID}},
		{"users cannot have api keys", `INSERT INTO auth.api_keys (id, entity_id, entity_type, token_hash) VALUES ($1, $2, 'user', '\x04')`, []any{id.New(id.APIKey), userID}},
		{"api key entity type must match the entity", `INSERT INTO auth.api_keys (id, entity_id, entity_type, token_hash) VALUES ($1, $2, 'device', '\x04')`, []any{id.New(id.APIKey), saID}},
		{"revoked_by needs revoked_at", `UPDATE auth.api_keys SET revoked_by = $1 WHERE id = $2`, []any{userID, spareKey}},
		{"devices must be device entities", `INSERT INTO core.devices (entity_id, org_id, kind, name) VALUES ($1, $2, 'custom', 'Laptop')`, []any{saID, orgID}},
		{"device kind must be known", `UPDATE core.devices SET kind = 'robot' WHERE entity_id = $1`, []any{tcmID}},
		{"device names are unique per organization ignoring case", `UPDATE core.devices SET name = 'phone' WHERE entity_id = $1`, []any{tcmID}},
		{"device names cannot be blank", `UPDATE core.devices SET name = '  ' WHERE entity_id = $1`, []any{tcmID}},
		{"only mobile devices have a hardware id", `UPDATE core.devices SET hardware_id = 'ios:BBB' WHERE entity_id = $1`, []any{tcmID}},
		{"hardware ids are unique per organization", `UPDATE core.devices SET hardware_id = 'ios:AAA' WHERE entity_id = $1`, []any{spareID}},
		{"hardware ids cannot be blank", `UPDATE core.devices SET hardware_id = '  ' WHERE entity_id = $1`, []any{spareID}},
		{"a device connects to a vehicle once", `INSERT INTO core.device_vehicles (org_id, device_id, vehicle_id, api_key_id) VALUES ($1, $2, $3, $4)`, []any{orgID, phoneID, vehicleID, spareKey}},
		{"a device cannot connect to another organization's vehicle", `INSERT INTO core.device_vehicles (org_id, device_id, vehicle_id, api_key_id) VALUES ($1, $2, $3, $4)`, []any{otherOrgID, phoneID, otherVehicleID, spareKey}},
		{"each connection has its own key", `INSERT INTO core.device_vehicles (org_id, device_id, vehicle_id, api_key_id) VALUES ($1, $2, $3, $4)`, []any{orgID, tcmID, vehicleID, phoneKey}},
	}
	for _, tc := range rejected {
		if _, err := db.ExecContext(ctx, tc.query, tc.args...); err == nil {
			t.Errorf("%s: statement succeeded, want constraint violation", tc.name)
		}
	}

	mustExec(t, db, `INSERT INTO core.devices (entity_id, org_id, kind, name, hardware_id) VALUES ($1, $2, 'mobile', 'Phone', 'ios:AAA')`, otherPhoneID, otherOrgID)

	mustExec(t, db, `DELETE FROM auth.entities WHERE id = $1`, phoneID)
	var n int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM core.devices WHERE entity_id = $1) + (SELECT count(*) FROM core.device_vehicles WHERE device_id = $1) + (SELECT count(*) FROM auth.api_keys WHERE entity_id = $1)`, phoneID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("deleting the device entity left %d device row(s), connection(s) and key(s), want cascade", n)
	}
}

func TestDashboardConstraints(t *testing.T) {
	db := freshDatabase(t)
	migrateUp(t, db)
	ctx := context.Background()

	userID := id.New(id.Entity)
	orgID := id.New(id.Organization)
	otherOrgID := id.New(id.Organization)
	dashID := id.New(id.Dashboard)
	otherDashID := id.New(id.Dashboard)
	mustExec(t, db, `INSERT INTO auth.entities (id, type, email) VALUES ($1, 'user', 'owner@example.com')`, userID)
	mustExec(t, db, `INSERT INTO core.organizations (id, slug, name) VALUES ($1, 'gaucho-racing', 'Gaucho Racing'), ($2, 'sandbox', 'Sandbox')`, orgID, otherOrgID)
	mustExec(t, db, `INSERT INTO core.dashboards (id, org_id, scope, title, created_by) VALUES ($1, $2, 'template', 'Driver review', $3)`, dashID, orgID, userID)
	mustExec(t, db, `INSERT INTO core.dashboards (id, org_id, scope, owner_id, title) VALUES ($1, $2, 'personal', $3, 'Mine')`, otherDashID, otherOrgID, userID)
	mustExec(t, db, `INSERT INTO core.dashboard_versions (dashboard_id, version, doc, doc_schema) VALUES ($1, 1, '{}', 1)`, dashID)
	mustExec(t, db, `INSERT INTO core.saved_views (id, org_id, owner_id, name, state) VALUES ($1, $2, $3, 'Usual', '{}')`, id.New(id.SavedView), orgID, userID)
	mustExec(t, db, `INSERT INTO core.share_links (id, org_id, dashboard_id, dashboard_version, state) VALUES ($1, $2, $3, 1, '{}')`, id.New(id.ShareLink), orgID, dashID)

	rejected := []struct {
		name  string
		query string
		args  []any
	}{
		{"dashboard id must have the dashboard prefix", `INSERT INTO core.dashboards (id, org_id, scope, title) VALUES ($1, $2, 'template', 'X')`, []any{id.New(id.Vehicle), orgID}},
		{"dashboard scope must be known", `INSERT INTO core.dashboards (id, org_id, scope, title) VALUES ($1, $2, 'org', 'X')`, []any{id.New(id.Dashboard), orgID}},
		{"personal dashboards need an owner", `INSERT INTO core.dashboards (id, org_id, scope, title) VALUES ($1, $2, 'personal', 'X')`, []any{id.New(id.Dashboard), orgID}},
		{"templates have no owner", `INSERT INTO core.dashboards (id, org_id, scope, owner_id, title) VALUES ($1, $2, 'template', $3, 'X')`, []any{id.New(id.Dashboard), orgID, userID}},
		{"a fork names the version it copied", `INSERT INTO core.dashboards (id, org_id, scope, owner_id, title, forked_from) VALUES ($1, $2, 'personal', $3, 'X', $4)`, []any{id.New(id.Dashboard), orgID, userID, dashID}},
		{"a fork copies an existing version", `INSERT INTO core.dashboards (id, org_id, scope, owner_id, title, forked_from, forked_from_version) VALUES ($1, $2, 'personal', $3, 'X', $4, 9)`, []any{id.New(id.Dashboard), orgID, userID, dashID}},
		{"dashboard titles cannot be blank", `UPDATE core.dashboards SET title = '  ' WHERE id = $1`, []any{dashID}},
		{"archived_by needs archived_at", `UPDATE core.dashboards SET archived_by = $1 WHERE id = $2`, []any{userID, dashID}},
		{"a version number is used once per dashboard", `INSERT INTO core.dashboard_versions (dashboard_id, version, doc, doc_schema) VALUES ($1, 1, '{}', 1)`, []any{dashID}},
		{"versions start at 1", `INSERT INTO core.dashboard_versions (dashboard_id, version, doc, doc_schema) VALUES ($1, 0, '{}', 1)`, []any{dashID}},
		{"a dashboard document is an object", `INSERT INTO core.dashboard_versions (dashboard_id, version, doc, doc_schema) VALUES ($1, 2, '[]', 1)`, []any{dashID}},
		{"saved view id must have the saved view prefix", `INSERT INTO core.saved_views (id, org_id, owner_id, name, state) VALUES ($1, $2, $3, 'X', '{}')`, []any{id.New(id.Dashboard), orgID, userID}},
		{"saved view names are unique per owner, even without a dashboard", `INSERT INTO core.saved_views (id, org_id, owner_id, name, state) VALUES ($1, $2, $3, 'Usual', '{}')`, []any{id.New(id.SavedView), orgID, userID}},
		{"a saved view cannot target another organization's dashboard", `INSERT INTO core.saved_views (id, org_id, dashboard_id, owner_id, name, state) VALUES ($1, $2, $3, $4, 'X', '{}')`, []any{id.New(id.SavedView), orgID, otherDashID, userID}},
		{"share link id must have the share link prefix", `INSERT INTO core.share_links (id, org_id, dashboard_id, dashboard_version, state) VALUES ($1, $2, $3, 1, '{}')`, []any{id.New(id.Dashboard), orgID, dashID}},
		{"a share link pins an existing version", `INSERT INTO core.share_links (id, org_id, dashboard_id, dashboard_version, state) VALUES ($1, $2, $3, 2, '{}')`, []any{id.New(id.ShareLink), orgID, dashID}},
		{"a share link cannot cross organizations", `INSERT INTO core.share_links (id, org_id, dashboard_id, dashboard_version, state) VALUES ($1, $2, $3, 1, '{}')`, []any{id.New(id.ShareLink), otherOrgID, dashID}},
	}
	for _, tc := range rejected {
		if _, err := db.ExecContext(ctx, tc.query, tc.args...); err == nil {
			t.Errorf("%s: statement succeeded, want constraint violation", tc.name)
		}
	}

	forkID := id.New(id.Dashboard)
	mustExec(t, db, `INSERT INTO core.dashboards (id, org_id, scope, owner_id, title, forked_from, forked_from_version) VALUES ($1, $2, 'personal', $3, 'My review', $4, 1)`, forkID, orgID, userID, dashID)

	mustExec(t, db, `DELETE FROM core.dashboards WHERE id = $1`, dashID)
	var n int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM core.dashboard_versions WHERE dashboard_id = $1) + (SELECT count(*) FROM core.share_links WHERE dashboard_id = $1)`, dashID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("deleting the dashboard left %d version(s) and share link(s), want cascade", n)
	}
	var forkedFrom sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT forked_from FROM core.dashboards WHERE id = $1`, forkID).Scan(&forkedFrom); err != nil {
		t.Fatal(err)
	}
	if forkedFrom.Valid {
		t.Errorf("fork still points at deleted template %q, want NULL", forkedFrom.String)
	}

	mustExec(t, db, `DELETE FROM auth.entities WHERE id = $1`, userID)
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM core.dashboards WHERE owner_id = $1) + (SELECT count(*) FROM core.saved_views WHERE owner_id = $1)`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("deleting the owner left %d personal dashboard(s) and saved view(s), want cascade", n)
	}
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
