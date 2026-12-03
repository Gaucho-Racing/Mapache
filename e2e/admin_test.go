package e2e

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAdminPages(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	pages := []struct {
		path string
		want string
	}{
		{"/admin/", "Overview"},
		{"/admin/entities?q=" + url.QueryEscape(e.Email), e.ID},
		{"/admin/entities/" + e.ID, e.Email},
		{"/admin/sessions?entity=" + e.ID, s.SessionID},
		{"/admin/sessions/" + s.SessionID, "login_succeeded"},
		{"/admin/events?entity=" + e.ID, "login_succeeded"},
		{"/admin/tables", "password_credentials"},
		{"/admin/tables/auth/entities", "citext"},
		{"/admin/tokens", "Paste an access token"},
	}
	for _, p := range pages {
		t.Run(p.path, func(t *testing.T) {
			r := call(t, http.MethodGet, p.path, nil, "").expect(t, http.StatusOK)
			if !strings.Contains(string(r.Body), p.want) {
				t.Errorf("page does not mention %q", p.want)
			}
		})
	}

	call(t, http.MethodGet, "/admin", nil, "").expect(t, http.StatusOK)
	call(t, http.MethodGet, "/admin/entities/ent_missing", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/admin/tables/auth/missing", nil, "").expect(t, http.StatusNotFound)
}

func TestAdminDisableAccount(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	postForm(t, "/admin/entities/"+e.ID+"/disable", nil).expect(t, http.StatusSeeOther)
	r := call(t, http.MethodPost, "/api/auth/login", map[string]string{"email": e.Email, "password": testPassword}, "").
		expect(t, http.StatusForbidden)
	if msg := r.message(t); msg != "account is disabled" {
		t.Errorf("disabled login message = %q", msg)
	}
	refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
	assertRevoked(t, s.SessionID, "disabled")

	postForm(t, "/admin/entities/"+e.ID+"/enable", nil).expect(t, http.StatusSeeOther)
	loginAs(t, e.Email, testPassword)
}

func TestAdminRevokeSession(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	r := postForm(t, "/admin/sessions/"+s.SessionID+"/revoke?return=//evil.example/", nil).expect(t, http.StatusSeeOther)
	if loc := r.location(); !strings.HasSuffix(loc, "/admin/sessions/"+s.SessionID) {
		t.Errorf("revoke redirected to %q, want the session page", loc)
	}
	refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
	assertRevoked(t, s.SessionID, "admin")
}

func TestAdminTokenInspector(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)
	inspect := func(token string) string {
		return string(postForm(t, "/admin/tokens", url.Values{"token": {token}}).expect(t, http.StatusOK).Body)
	}

	if page := inspect("Bearer " + s.AccessToken); !strings.Contains(page, "Valid: auth would accept") || !strings.Contains(page, s.SessionID) {
		t.Error("valid token not reported as valid with its session")
	}
	tampered := s.AccessToken[:len(s.AccessToken)-4] + "AAAA"
	if page := inspect(tampered); !strings.Contains(page, "Invalid: auth would reject") {
		t.Error("tampered token not reported as invalid")
	}
	if page := inspect("not.a.jwt"); !strings.Contains(page, "Not a decodable JWT") {
		t.Error("garbage not reported as undecodable")
	}
}
