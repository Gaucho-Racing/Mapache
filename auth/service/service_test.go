package service

import (
	"errors"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/auth/internal/testdb"
	"github.com/gaucho-racing/mapache/pkg/model"
)

const testPassword = "hunter2-but-longer"

func setup(t *testing.T) *model.User {
	t.Helper()
	database.DB = testdb.New(t)
	InitializeKeys()
	t.Cleanup(func() { now = time.Now })
	user, err := CreateUser("driver@gauchoracing.com", "Test Driver", testPassword)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return user
}

func login(t *testing.T) *Session {
	t.Helper()
	s, err := Login("driver@gauchoracing.com", testPassword, "203.0.113.7", "test")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return s
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword("correct horse", h); !ok {
		t.Fatal("correct password rejected")
	}
	if ok, _ := VerifyPassword("wrong horse", h); ok {
		t.Fatal("wrong password accepted")
	}
	if _, err := VerifyPassword("x", "plaintext"); err == nil {
		t.Fatal("malformed hash accepted")
	}
}

func TestCreateUserValidates(t *testing.T) {
	setup(t)
	cases := []struct {
		email, name, pw string
		want            error
	}{
		{"not-an-email", "X", testPassword, ErrInvalidEmail},
		{"new@gauchoracing.com", " ", testPassword, ErrInvalidName},
		{"new@gauchoracing.com", "X", "short", ErrPasswordLen},
		{"DRIVER@gauchoracing.com", "X", testPassword, ErrEmailTaken},
	}
	for _, tc := range cases {
		if _, err := CreateUser(tc.email, tc.name, tc.pw); !errors.Is(err, tc.want) {
			t.Errorf("CreateUser(%q) = %v, want %v", tc.email, err, tc.want)
		}
	}
}

func TestLogin(t *testing.T) {
	user := setup(t)
	claims, err := ValidateJWT(login(t).AccessToken)
	if err != nil {
		t.Fatalf("ValidateJWT: %v", err)
	}
	if claims.Subject != user.ID || claims.EntityType != model.EntityTypeUser {
		t.Fatalf("claims = %+v", claims)
	}
	if _, err := Login("driver@gauchoracing.com", "wrong-password", "203.0.113.7", "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := Login("nobody@gauchoracing.com", testPassword, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("unknown email: %v", err)
	}

	var kinds []model.AuthEventKind
	database.DB.Model(&model.AuthEvent{}).Order("id").Pluck("event", &kinds)
	want := []model.AuthEventKind{model.AuthEventLoginSucceeded, model.AuthEventLoginFailed, model.AuthEventLoginFailed}
	if len(kinds) != len(want) {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
}

func TestLoginRejectsDisabled(t *testing.T) {
	user := setup(t)
	database.DB.Model(&model.Entity{}).Where("id = ?", user.ID).Update("disabled_at", time.Now())
	if _, err := Login(user.Email, testPassword, "203.0.113.7", "test"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Login = %v, want ErrDisabled", err)
	}
}

func TestRefreshRotates(t *testing.T) {
	setup(t)
	first := login(t)
	second, err := Refresh(first.RefreshToken, "203.0.113.7", "test")
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	if _, err := Refresh(second.RefreshToken, "203.0.113.7", "test"); err != nil {
		t.Fatalf("Refresh with rotated token: %v", err)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	setup(t)
	stolen := login(t)
	legit, err := Refresh(stolen.RefreshToken, "203.0.113.7", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(stolen.RefreshToken, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("replayed token: %v", err)
	}
	if _, err := Refresh(legit.RefreshToken, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("token from revoked family: %v", err)
	}
}

func TestRefreshRejectsBadAndExpired(t *testing.T) {
	setup(t)
	session := login(t)
	for _, raw := range []string{"", "garbage", "rt_nope.secret", session.RefreshToken + "x"} {
		if _, err := Refresh(raw, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Errorf("Refresh(%q) = %v", raw, err)
		}
	}
	now = func() time.Time { return time.Now().Add(RefreshTTL + time.Minute) }
	if _, err := Refresh(session.RefreshToken, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expired token: %v", err)
	}
}

func TestLogout(t *testing.T) {
	setup(t)
	session := login(t)
	if err := Logout(session.RefreshToken, "203.0.113.7", "test"); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := Refresh(session.RefreshToken, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("Refresh after logout = %v", err)
	}
	if err := Logout("garbage", "203.0.113.7", "test"); err != nil {
		t.Fatalf("Logout(garbage): %v", err)
	}
}
