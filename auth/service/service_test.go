package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/auth/internal/testdb"
	"github.com/gaucho-racing/mapache/auth/token"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

var meta = RequestMeta{IP: "203.0.113.7", UserAgent: "service-test"}

const testPassword = "hunter2-but-longer"

func newService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db := testdb.New(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(db, token.NewSigner(key, 15*time.Minute), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return svc, db
}

func mustCreateUser(t *testing.T, svc *Service, email string) *model.User {
	t.Helper()
	u, err := svc.CreateUser(context.Background(), email, "Test Driver", testPassword)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return u
}

func events(t *testing.T, db *gorm.DB) []model.AuthEventKind {
	t.Helper()
	var kinds []model.AuthEventKind
	if err := db.Model(&model.AuthEvent{}).Order("id").Pluck("event", &kinds).Error; err != nil {
		t.Fatal(err)
	}
	return kinds
}

func TestCreateUserValidates(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	mustCreateUser(t, svc, "driver@gauchoracing.com")

	cases := []struct {
		email, name, pw string
		want            error
	}{
		{"not-an-email", "X", testPassword, ErrInvalidEmail},
		{"Driver <d@x.com>", "X", testPassword, ErrInvalidEmail},
		{"new@gauchoracing.com", "  ", testPassword, ErrInvalidName},
		{"new@gauchoracing.com", "X", "short", ErrPasswordLength},
		{"DRIVER@gauchoracing.com", "X", testPassword, ErrEmailTaken},
	}
	for _, tc := range cases {
		if _, err := svc.CreateUser(ctx, tc.email, tc.name, tc.pw); !errors.Is(err, tc.want) {
			t.Errorf("CreateUser(%q, %q) = %v, want %v", tc.email, tc.name, err, tc.want)
		}
	}
}

func TestLoginIssuesVerifiableSession(t *testing.T) {
	svc, db := newService(t)
	ctx := context.Background()
	user := mustCreateUser(t, svc, "driver@gauchoracing.com")

	session, err := svc.Login(ctx, " Driver@GauchoRacing.com ", testPassword, meta)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	claims, err := svc.Signer().Verify(session.AccessToken)
	if err != nil {
		t.Fatalf("Verify access token: %v", err)
	}
	if claims.Subject != user.ID || claims.EntityType != model.EntityTypeUser {
		t.Fatalf("claims = %+v, want subject %s", claims, user.ID)
	}

	var reloaded model.User
	if err := db.Where("id = ?", user.ID).Take(&reloaded).Error; err != nil {
		t.Fatal(err)
	}
	if reloaded.LastLoginAt == nil {
		t.Error("last_login_at was not set")
	}

	var ev model.AuthEvent
	if err := db.Where("event = ?", model.AuthEventLoginSucceeded).Take(&ev).Error; err != nil {
		t.Fatalf("load login event: %v", err)
	}
	if ev.TokenJTI == nil || *ev.TokenJTI != claims.ID || ev.IP != meta.IP || ev.UserAgent != meta.UserAgent {
		t.Errorf("login event = %+v", ev)
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	svc, db := newService(t)
	ctx := context.Background()
	mustCreateUser(t, svc, "driver@gauchoracing.com")

	if _, err := svc.Login(ctx, "driver@gauchoracing.com", "wrong-password", meta); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong password: %v, want ErrInvalidCredentials", err)
	}
	if _, err := svc.Login(ctx, "nobody@gauchoracing.com", testPassword, meta); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("unknown email: %v, want ErrInvalidCredentials", err)
	}
	got := events(t, db)
	if len(got) != 2 || got[0] != model.AuthEventLoginFailed || got[1] != model.AuthEventLoginFailed {
		t.Errorf("events = %v, want two login_failed", got)
	}
}

func TestLoginRejectsDisabledEntity(t *testing.T) {
	svc, db := newService(t)
	user := mustCreateUser(t, svc, "driver@gauchoracing.com")
	if err := db.Model(&model.Entity{}).Where("id = ?", user.ID).Update("disabled_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(context.Background(), user.Email, testPassword, meta); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Login = %v, want ErrDisabled", err)
	}
}

func TestRefreshRotates(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	mustCreateUser(t, svc, "driver@gauchoracing.com")

	first, err := svc.Login(ctx, "driver@gauchoracing.com", testPassword, meta)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Refresh(ctx, first.RefreshToken, meta)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	if _, err := svc.Signer().Verify(second.AccessToken); err != nil {
		t.Fatalf("rotated access token does not verify: %v", err)
	}
	if _, err := svc.Refresh(ctx, second.RefreshToken, meta); err != nil {
		t.Fatalf("Refresh with rotated token: %v", err)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	svc, db := newService(t)
	ctx := context.Background()
	mustCreateUser(t, svc, "driver@gauchoracing.com")

	stolen, err := svc.Login(ctx, "driver@gauchoracing.com", testPassword, meta)
	if err != nil {
		t.Fatal(err)
	}
	legit, err := svc.Refresh(ctx, stolen.RefreshToken, meta)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Refresh(ctx, stolen.RefreshToken, meta); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("replayed token: %v, want ErrInvalidRefreshToken", err)
	}
	if _, err := svc.Refresh(ctx, legit.RefreshToken, meta); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("token from revoked family: %v, want ErrInvalidRefreshToken", err)
	}
	var live int64
	if err := db.Model(&model.RefreshToken{}).Where("revoked_at IS NULL").Count(&live).Error; err != nil {
		t.Fatal(err)
	}
	if live != 0 {
		t.Fatalf("%d refresh tokens still live after reuse", live)
	}
}

func TestRefreshRejectsTamperedAndExpired(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	mustCreateUser(t, svc, "driver@gauchoracing.com")
	session, err := svc.Login(ctx, "driver@gauchoracing.com", testPassword, meta)
	if err != nil {
		t.Fatal(err)
	}

	for _, raw := range []string{"", "garbage", "rt_nope.secret", session.RefreshToken + "x", "usr_01JGY5FZ7RQV8S3N0X4M6K2W1H.secret"} {
		if _, err := svc.Refresh(ctx, raw, meta); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Errorf("Refresh(%q) = %v, want ErrInvalidRefreshToken", raw, err)
		}
	}

	svc.now = func() time.Time { return time.Now().Add(RefreshTTL + time.Minute) }
	if _, err := svc.Refresh(ctx, session.RefreshToken, meta); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expired token: %v, want ErrInvalidRefreshToken", err)
	}
}

func TestRefreshRejectsDisabledEntity(t *testing.T) {
	svc, db := newService(t)
	ctx := context.Background()
	user := mustCreateUser(t, svc, "driver@gauchoracing.com")
	session, err := svc.Login(ctx, user.Email, testPassword, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Entity{}).Where("id = ?", user.ID).Update("disabled_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, session.RefreshToken, meta); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Refresh = %v, want ErrDisabled", err)
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	svc, db := newService(t)
	ctx := context.Background()
	mustCreateUser(t, svc, "driver@gauchoracing.com")
	session, err := svc.Login(ctx, "driver@gauchoracing.com", testPassword, meta)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Logout(ctx, session.RefreshToken, meta); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Refresh(ctx, session.RefreshToken, meta); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("Refresh after logout = %v, want ErrInvalidRefreshToken", err)
	}
	if err := svc.Logout(ctx, session.RefreshToken, meta); err != nil {
		t.Fatalf("second Logout: %v", err)
	}
	if err := svc.Logout(ctx, "garbage", meta); err != nil {
		t.Fatalf("Logout(garbage): %v", err)
	}
	got := events(t, db)
	if len(got) != 2 || got[1] != model.AuthEventLoggedOut {
		t.Errorf("events = %v, want login_succeeded then one logged_out", got)
	}
}

func TestIdentity(t *testing.T) {
	svc, _ := newService(t)
	user := mustCreateUser(t, svc, "driver@gauchoracing.com")
	got, err := svc.Identity(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Entity.Type != model.EntityTypeUser || got.User == nil || got.User.Email != user.Email {
		t.Fatalf("Identity = %+v", got)
	}
	if _, err := svc.Identity(context.Background(), "usr_01JGY5FZ7RQV8S3N0X4M6K2W1H"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Identity(unknown) = %v, want ErrNotFound", err)
	}
}
