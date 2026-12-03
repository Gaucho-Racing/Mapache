package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/auth/internal/testdb"
	"github.com/gaucho-racing/mapache/pkg/model"
)

const testPassword = "hunter2-but-longer"

func setup(t *testing.T) *model.PasswordCredential {
	t.Helper()
	database.DB = testdb.New(t)
	InitializeKeys()
	t.Cleanup(func() { now = time.Now })
	credential, err := Register("driver@gauchoracing.com", testPassword)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return credential
}

func login(t *testing.T) *Session {
	t.Helper()
	s, err := Login("driver@gauchoracing.com", testPassword, "203.0.113.7", "test")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return s
}

func assertRevoked(t *testing.T, sessionID string, reason model.RevokeReason) {
	t.Helper()
	var session model.Session
	if err := database.DB.Where("id = ?", sessionID).Take(&session).Error; err != nil {
		t.Fatalf("load session: %v", err)
	}
	if session.RevokedReason == nil || *session.RevokedReason != reason {
		t.Errorf("session %s revoked_reason = %v, want %s", sessionID, session.RevokedReason, reason)
	}
	var events []model.AuthEvent
	database.DB.Where("session_id = ? AND event = ?", sessionID, model.AuthEventSessionRevoked).Find(&events)
	if len(events) != 1 || events[0].Reason == nil || *events[0].Reason != reason {
		t.Errorf("session %s revocation events = %+v, want one with reason %s", sessionID, events, reason)
	}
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

func TestRegisterValidates(t *testing.T) {
	setup(t)
	cases := []struct {
		email, pw string
		want      error
	}{
		{"not-an-email", testPassword, ErrInvalidEmail},
		{"Driver <new@gauchoracing.com>", testPassword, ErrInvalidEmail},
		{"new@gauchoracing.com", "short", ErrPasswordLen},
		{"DRIVER@gauchoracing.com", testPassword, ErrEmailTaken},
	}
	for _, tc := range cases {
		if _, err := Register(tc.email, tc.pw); !errors.Is(err, tc.want) {
			t.Errorf("Register(%q) = %v, want %v", tc.email, err, tc.want)
		}
	}
	var entities int64
	database.DB.Model(&model.Entity{}).Count(&entities)
	if entities != 1 {
		t.Errorf("entities = %d, want 1; a failed registration left an orphan", entities)
	}
}

func TestLogin(t *testing.T) {
	credential := setup(t)
	session := login(t)
	claims, err := ValidateJWT(session.AccessToken)
	if err != nil {
		t.Fatalf("ValidateJWT: %v", err)
	}
	if !strings.HasPrefix(session.RefreshToken, "mprt_") || !strings.HasPrefix(claims.ID, "mpat_") {
		t.Fatalf("token prefixes: refresh %q, jti %q", session.RefreshToken[:5], claims.ID)
	}
	if claims.Subject != credential.EntityID || claims.EntityType != model.EntityTypeUser || claims.SessionID != session.SessionID {
		t.Fatalf("claims = %+v", claims)
	}
	var stored model.Session
	if err := database.DB.Where("id = ?", session.SessionID).Take(&stored).Error; err != nil {
		t.Fatalf("load session: %v", err)
	}
	if stored.EntityID != credential.EntityID || stored.IP != "203.0.113.7" || !stored.ExpiresAt.Equal(session.RefreshExpiresAt) {
		t.Fatalf("stored session = %+v", stored)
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
	credential := setup(t)
	database.DB.Model(&model.Entity{}).Where("id = ?", credential.EntityID).Update("disabled_at", time.Now())
	if _, err := Login(credential.Email, testPassword, "203.0.113.7", "test"); !errors.Is(err, ErrDisabled) {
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
	if second.SessionID != first.SessionID {
		t.Fatalf("refresh moved to session %s from %s", second.SessionID, first.SessionID)
	}
	if !second.RefreshExpiresAt.Equal(first.RefreshExpiresAt) {
		t.Fatalf("refresh moved session expiry from %v to %v", first.RefreshExpiresAt, second.RefreshExpiresAt)
	}
	if _, err := Refresh(second.RefreshToken, "203.0.113.7", "test"); err != nil {
		t.Fatalf("Refresh with rotated token: %v", err)
	}
}

func TestSessionEndsAtCapDespiteRefreshing(t *testing.T) {
	setup(t)
	session := login(t)
	for _, day := range []int{2, 4, 6} {
		now = func() time.Time { return time.Now().Add(time.Duration(day) * 24 * time.Hour) }
		next, err := Refresh(session.RefreshToken, "203.0.113.7", "test")
		if err != nil {
			t.Fatalf("Refresh on day %d: %v", day, err)
		}
		session = next
	}
	now = func() time.Time { return time.Now().Add(SessionTTL + time.Minute) }
	if _, err := Refresh(session.RefreshToken, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("Refresh after the cap = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestRefreshReuseRevokesSession(t *testing.T) {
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
		t.Fatalf("token from revoked session: %v", err)
	}
	assertRevoked(t, stolen.SessionID, model.RevokeReasonReuse)
}

func TestRefreshRejectsBadAndExpired(t *testing.T) {
	setup(t)
	session := login(t)
	for _, raw := range []string{"", "garbage", "mprt_nope.secret", session.RefreshToken + "x"} {
		if _, err := Refresh(raw, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Errorf("Refresh(%q) = %v", raw, err)
		}
	}
	now = func() time.Time { return time.Now().Add(SessionTTL + time.Minute) }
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
	if err := Logout(session.RefreshToken, "203.0.113.7", "test"); err != nil {
		t.Fatalf("second Logout: %v", err)
	}
	assertRevoked(t, session.SessionID, model.RevokeReasonLogout)
	if err := Logout("garbage", "203.0.113.7", "test"); err != nil {
		t.Fatalf("Logout(garbage): %v", err)
	}
}

func TestChangePasswordRevokesSessions(t *testing.T) {
	credential := setup(t)
	session := login(t)
	if err := ChangePassword(credential.EntityID, "wrong-password", "brand-new-password", "203.0.113.7", "test"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password: %v", err)
	}
	if err := ChangePassword(credential.EntityID, testPassword, "brand-new-password", "203.0.113.7", "test"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := Refresh(session.RefreshToken, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("old session still refreshes: %v", err)
	}
	assertRevoked(t, session.SessionID, model.RevokeReasonPasswordChange)
	if _, err := Login(credential.Email, testPassword, "203.0.113.7", "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	if _, err := Login(credential.Email, "brand-new-password", "203.0.113.7", "test"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}
