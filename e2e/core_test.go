package e2e

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

type user struct {
	ID    string
	Email string
	Token string
}

type org struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type role struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	System      bool     `json:"system"`
	Permissions []string `json:"permissions"`
	Members     int      `json:"members"`
}

type member struct {
	EntityID  string  `json:"entity_id"`
	Email     string  `json:"email"`
	FirstName *string `json:"first_name"`
	Roles     []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"roles"`
}

type permissions struct {
	Owner       bool     `json:"owner"`
	Permissions []string `json:"permissions"`
}

func newUser(t *testing.T) user {
	t.Helper()
	e := registerUser(t)
	return user{ID: e.ID, Email: e.Email, Token: loginAs(t, e.Email, testPassword).AccessToken}
}

func newSlug() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return "e2e-" + hex.EncodeToString(b)
}

func createOrg(t *testing.T, owner user) org {
	t.Helper()
	var o org
	call(t, http.MethodPost, "/api/core/orgs", map[string]string{"name": "E2E Racing", "slug": newSlug()}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &o)
	return o
}

func rolesOf(t *testing.T, o org, u user) map[string]role {
	t.Helper()
	var list []role
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/roles", nil, u.Token).expect(t, http.StatusOK).decode(t, &list)
	out := map[string]role{}
	for _, r := range list {
		out[r.Name] = r
	}
	return out
}

func permissionsOf(t *testing.T, o org, u user) permissions {
	t.Helper()
	var p permissions
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/permissions", nil, u.Token).expect(t, http.StatusOK).decode(t, &p)
	return p
}

// invite sends a direct invite and returns its ID.
func invite(t *testing.T, o org, inviter user, email string, roleIDs ...string) string {
	t.Helper()
	var created struct {
		ID        string `json:"id"`
		EmailSent bool   `json:"email_sent"`
	}
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": email, "role_ids": roleIDs}, inviter.Token).
		expect(t, http.StatusCreated).decode(t, &created)
	if created.ID == "" {
		t.Fatal("invite response has no id")
	}
	return created.ID
}

// join adds a fresh user to the organization through an invite.
func join(t *testing.T, o org, inviter user, roleIDs ...string) user {
	t.Helper()
	u := newUser(t)
	inviteID := invite(t, o, inviter, u.Email, roleIDs...)
	call(t, http.MethodPost, "/api/core/invites/"+inviteID+"/accept", nil, u.Token).expect(t, http.StatusOK)
	return u
}

type receivedInvite struct {
	ID  string `json:"id"`
	Org struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"org"`
	Roles     []struct{ ID string } `json:"roles"`
	InvitedBy *string               `json:"invited_by"`
}

func receivedInvites(t *testing.T, u user) []receivedInvite {
	t.Helper()
	var invites []receivedInvite
	call(t, http.MethodGet, "/api/core/invites", nil, u.Token).expect(t, http.StatusOK).decode(t, &invites)
	return invites
}

func TestCoreRequiresAccessToken(t *testing.T) {
	call(t, http.MethodGet, "/api/core/orgs", nil, "").expect(t, http.StatusUnauthorized)
	call(t, http.MethodGet, "/api/core/orgs", nil, "not-a-jwt").expect(t, http.StatusUnauthorized)
	call(t, http.MethodGet, "/api/core/ping", nil, "").expect(t, http.StatusOK)
}

func TestProfile(t *testing.T) {
	u := newUser(t)
	var blank struct {
		Entity struct {
			Email string `json:"email"`
		} `json:"entity"`
		FirstName *string `json:"first_name"`
	}
	call(t, http.MethodGet, "/api/core/users/@me", nil, u.Token).expect(t, http.StatusOK).decode(t, &blank)
	if blank.Entity.Email != u.Email || blank.FirstName != nil {
		t.Errorf("user before saving a profile = %+v, want the entity (%s) and a null first_name", blank, u.Email)
	}
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": " ", "last_name": "Rivera"}, u.Token).
		expect(t, http.StatusBadRequest)

	var profile struct {
		EntityID string `json:"entity_id"`
		Entity   struct {
			ID    string `json:"id"`
			Type  string `json:"type"`
			Email string `json:"email"`
		} `json:"entity"`
		FirstName string  `json:"first_name"`
		LastName  string  `json:"last_name"`
		AvatarURL *string `json:"avatar_url"`
	}
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": " Alex ", "last_name": "Rivera"}, u.Token).
		expect(t, http.StatusOK).decode(t, &profile)
	if profile.EntityID != u.ID || profile.Entity.ID != u.ID || profile.Entity.Type != "user" || profile.Entity.Email != u.Email || profile.FirstName != "Alex" || profile.AvatarURL != nil {
		t.Fatalf("profile = %+v, want %s with its user entity (%s), trimmed names and no avatar", profile, u.ID, u.Email)
	}
	call(t, http.MethodGet, "/api/core/users/@me", nil, u.Token).expect(t, http.StatusOK)

	stranger := newUser(t)
	call(t, http.MethodGet, "/api/core/users/"+u.ID, nil, stranger.Token).expect(t, http.StatusNotFound)
	o := createOrg(t, u)
	colleague := join(t, o, u)
	call(t, http.MethodGet, "/api/core/users/"+u.ID, nil, colleague.Token).expect(t, http.StatusOK)
}

func TestCreateOrganization(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)

	call(t, http.MethodPost, "/api/core/orgs", map[string]string{"name": "Dup", "slug": o.Slug}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, "/api/core/orgs", map[string]string{"name": "Bad", "slug": "Bad_Slug"}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, "/api/core/orgs", map[string]string{"slug": newSlug()}, owner.Token).expect(t, http.StatusBadRequest)

	var orgs []org
	call(t, http.MethodGet, "/api/core/orgs", nil, owner.Token).expect(t, http.StatusOK).decode(t, &orgs)
	if !slices.ContainsFunc(orgs, func(x org) bool { return x.ID == o.ID }) {
		t.Errorf("creator's organizations %+v do not include %s", orgs, o.ID)
	}

	roles := rolesOf(t, o, owner)
	if !roles["Owner"].System || roles["Owner"].Members != 1 || roles["Admin"].System || roles["Member"].ID == "" {
		t.Errorf("default roles = %+v, want a system Owner held by the creator plus Admin and Member", roles)
	}
	if p := permissionsOf(t, o, owner); !p.Owner || !slices.Contains(p.Permissions, "org.delete") {
		t.Errorf("creator permissions = %+v, want owner with every permission", p)
	}

	outsider := newUser(t)
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/members", nil, outsider.Token).expect(t, http.StatusNotFound)

	var updated org
	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID, map[string]string{"name": "Renamed"}, owner.Token).
		expect(t, http.StatusOK).decode(t, &updated)
	if updated.Name != "Renamed" || updated.Slug != o.Slug {
		t.Errorf("updated organization = %+v, want only the name changed", updated)
	}
}

func TestInviteAndAccept(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	memberRole := rolesOf(t, o, owner)["Member"]

	invitee := newUser(t)
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": "Jordan", "last_name": "Chen"}, invitee.Token).
		expect(t, http.StatusOK)
	var created struct {
		ID        string `json:"id"`
		EmailSent bool   `json:"email_sent"`
	}
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": invitee.Email, "role_ids": []string{memberRole.ID}}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &created)
	if created.EmailSent {
		t.Error("email_sent = true without a Notify token")
	}
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": invitee.Email}, owner.Token).
		expect(t, http.StatusConflict)

	var pending []struct {
		Email string `json:"email"`
	}
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/invites", nil, owner.Token).expect(t, http.StatusOK).decode(t, &pending)
	if len(pending) != 1 || pending[0].Email != invitee.Email {
		t.Errorf("pending invites = %+v, want one for %s", pending, invitee.Email)
	}

	got := receivedInvites(t, invitee)
	if len(got) != 1 || got[0].ID != created.ID || got[0].Org.ID != o.ID || got[0].Org.Name != o.Name ||
		len(got[0].Roles) != 1 || got[0].Roles[0].ID != memberRole.ID || got[0].InvitedBy == nil || *got[0].InvitedBy != owner.Email {
		t.Fatalf("received invites = %+v, want the invite with its org, role and inviter", got)
	}

	stranger := newUser(t)
	if got := receivedInvites(t, stranger); len(got) != 0 {
		t.Errorf("someone else sees %d invite(s), want none", len(got))
	}
	call(t, http.MethodPost, "/api/core/invites/"+created.ID+"/accept", nil, stranger.Token).expect(t, http.StatusNotFound)

	call(t, http.MethodPost, "/api/core/invites/"+created.ID+"/accept", nil, invitee.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, "/api/core/invites/"+created.ID+"/accept", nil, invitee.Token).expect(t, http.StatusNotFound)
	if got := receivedInvites(t, invitee); len(got) != 0 {
		t.Errorf("received invites after accepting = %+v, want none", got)
	}

	var members []member
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/members", nil, invitee.Token).expect(t, http.StatusOK).decode(t, &members)
	i := slices.IndexFunc(members, func(m member) bool { return m.EntityID == invitee.ID })
	if i < 0 || members[i].Email != invitee.Email || members[i].FirstName == nil || *members[i].FirstName != "Jordan" ||
		len(members[i].Roles) != 1 || members[i].Roles[0].ID != memberRole.ID {
		t.Fatalf("members = %+v, want the invitee with their profile and the Member role", members)
	}
	if p := permissionsOf(t, o, invitee); p.Owner || !slices.Equal(p.Permissions, []string{"dashboards.create"}) {
		t.Errorf("invitee permissions = %+v, want only dashboards.create", p)
	}
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": newEmail()}, invitee.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": invitee.Email}, owner.Token).expect(t, http.StatusConflict)
}

func TestDeclinedAndRevokedInvitesCannotBeAccepted(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	invitee := newUser(t)

	declined := invite(t, o, owner, invitee.Email)
	call(t, http.MethodPost, "/api/core/invites/"+declined+"/decline", nil, invitee.Token).expect(t, http.StatusNoContent)
	if got := receivedInvites(t, invitee); len(got) != 0 {
		t.Errorf("received invites after declining = %+v, want none", got)
	}
	call(t, http.MethodPost, "/api/core/invites/"+declined+"/accept", nil, invitee.Token).expect(t, http.StatusNotFound)

	revoked := invite(t, o, owner, invitee.Email)
	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/invites/"+revoked, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodPost, "/api/core/invites/"+revoked+"/accept", nil, invitee.Token).expect(t, http.StatusNotFound)

	expired := invite(t, o, owner, invitee.Email)
	if _, err := db.Exec(`UPDATE core.invites SET expires_at = now() - interval '1 minute' WHERE id = $1`, expired); err != nil {
		t.Fatal(err)
	}
	call(t, http.MethodPost, "/api/core/invites/"+expired+"/accept", nil, invitee.Token).expect(t, http.StatusNotFound)
	invite(t, o, owner, invitee.Email)
}

type inviteCode struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Uses    int    `json:"uses"`
	MaxUses *int   `json:"max_uses"`
}

func createInviteCode(t *testing.T, o org, creator user, body map[string]any) inviteCode {
	t.Helper()
	var c inviteCode
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invite-codes", body, creator.Token).expect(t, http.StatusCreated).decode(t, &c)
	return c
}

func TestInviteCodes(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	base := "/api/core/orgs/" + o.ID + "/invite-codes"

	call(t, http.MethodPost, base, map[string]any{"role_ids": []string{roles["Owner"].ID}}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, base, map[string]any{"expires_at": time.Now().Add(-time.Minute)}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, base, map[string]any{"max_uses": 0}, owner.Token).expect(t, http.StatusBadRequest)

	code := createInviteCode(t, o, owner, map[string]any{"role_ids": []string{roles["Member"].ID}, "max_uses": 2})
	if !regexp.MustCompile(`^[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}$`).MatchString(code.Code) || code.Uses != 0 {
		t.Fatalf("invite code = %+v, want a fresh XXXX-XXXX-XXXX code", code)
	}

	first := newUser(t)
	typed := strings.ToLower(strings.ReplaceAll(code.Code, "-", ""))
	var preview struct {
		Org struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"org"`
		Roles  []struct{ ID string } `json:"roles"`
		Member bool                  `json:"member"`
	}
	call(t, http.MethodPost, "/api/core/invite-codes/preview", map[string]string{"code": typed}, first.Token).expect(t, http.StatusOK).decode(t, &preview)
	if preview.Org.ID != o.ID || preview.Org.Name != o.Name || preview.Member || len(preview.Roles) != 1 || preview.Roles[0].ID != roles["Member"].ID {
		t.Fatalf("preview = %+v, want the org and the Member role", preview)
	}
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": typed}, first.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": code.Code}, first.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, "/api/core/invite-codes/preview", map[string]string{"code": code.Code}, first.Token).expect(t, http.StatusOK).decode(t, &preview)
	if !preview.Member {
		t.Error("preview after joining says not a member")
	}
	var members []member
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/members", nil, owner.Token).expect(t, http.StatusOK).decode(t, &members)
	i := slices.IndexFunc(members, func(m member) bool { return m.EntityID == first.ID })
	if i < 0 || len(members[i].Roles) != 1 || members[i].Roles[0].ID != roles["Member"].ID {
		t.Fatalf("members = %+v, want the code's user with the Member role", members)
	}
	call(t, http.MethodPost, base, map[string]any{}, first.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodGet, base, nil, first.Token).expect(t, http.StatusForbidden)

	second := newUser(t)
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": code.Code}, second.Token).expect(t, http.StatusOK)
	third := newUser(t)
	call(t, http.MethodPost, "/api/core/invite-codes/preview", map[string]string{"code": code.Code}, third.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": code.Code}, third.Token).expect(t, http.StatusNotFound)

	var codes []inviteCode
	call(t, http.MethodGet, base, nil, owner.Token).expect(t, http.StatusOK).decode(t, &codes)
	if len(codes) != 1 || codes[0].Uses != 2 || codes[0].MaxUses == nil || *codes[0].MaxUses != 2 {
		t.Errorf("invite codes = %+v, want the code used twice of two", codes)
	}

	revoked := createInviteCode(t, o, owner, map[string]any{})
	call(t, http.MethodDelete, base+"/"+revoked.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": revoked.Code}, third.Token).expect(t, http.StatusNotFound)

	expired := createInviteCode(t, o, owner, map[string]any{"expires_at": time.Now().Add(time.Hour)})
	if _, err := db.Exec(`UPDATE core.invite_codes SET expires_at = now() - interval '1 minute' WHERE id = $1`, expired.ID); err != nil {
		t.Fatal(err)
	}
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": expired.Code}, third.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": "not-a-code"}, third.Token).expect(t, http.StatusNotFound)

	open := createInviteCode(t, o, owner, map[string]any{})
	call(t, http.MethodPost, "/api/core/invite-codes/redeem", map[string]string{"code": open.Code}, third.Token).expect(t, http.StatusOK)
	if p := permissionsOf(t, o, third); p.Owner || len(p.Permissions) != 0 {
		t.Errorf("permissions from a code without roles = %+v, want none", p)
	}
}

func TestCustomRolesGrantTheUnionOfPermissions(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	var recruiter, editor role
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/roles", map[string]any{"name": "Recruiter", "permissions": []string{"members.invite"}}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &recruiter)
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/roles", map[string]any{"name": "Editor", "permissions": []string{"org.update", "org.update"}}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &editor)
	if len(editor.Permissions) != 1 {
		t.Errorf("editor permissions = %v, want duplicates collapsed", editor.Permissions)
	}
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/roles", map[string]any{"name": "recruiter"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/roles", map[string]any{"name": "Bogus", "permissions": []string{"fly.car"}}, owner.Token).
		expect(t, http.StatusBadRequest)

	u := join(t, o, owner, recruiter.ID, editor.ID)
	p := permissionsOf(t, o, u)
	slices.Sort(p.Permissions)
	if !slices.Equal(p.Permissions, []string{"members.invite", "org.update"}) {
		t.Errorf("permissions = %v, want the union of both roles", p.Permissions)
	}

	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID+"/roles/"+editor.ID, map[string]any{"permissions": []string{}}, owner.Token).expect(t, http.StatusOK)
	if p := permissionsOf(t, o, u); !slices.Equal(p.Permissions, []string{"members.invite"}) {
		t.Errorf("permissions after editing the role = %v, want only members.invite", p.Permissions)
	}
	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/roles/"+recruiter.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	if p := permissionsOf(t, o, u); len(p.Permissions) != 0 {
		t.Errorf("permissions after deleting the role = %v, want none", p.Permissions)
	}

	ownerRole := rolesOf(t, o, owner)["Owner"]
	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID+"/roles/"+ownerRole.ID, map[string]any{"name": "Boss"}, owner.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/roles/"+ownerRole.ID, nil, owner.Token).expect(t, http.StatusForbidden)
}

func TestNobodyGrantsMoreThanTheyHold(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	admin := join(t, o, owner, roles["Admin"].ID)
	base := "/api/core/orgs/" + o.ID

	call(t, http.MethodPost, base+"/roles", map[string]any{"name": "Wrecker", "permissions": []string{"org.delete"}}, admin.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPut, base+"/members/"+admin.ID+"/roles", map[string]any{"role_ids": []string{roles["Admin"].ID, roles["Owner"].ID}}, admin.Token).
		expect(t, http.StatusForbidden)
	call(t, http.MethodPost, base+"/invites", map[string]any{"email": newEmail(), "role_ids": []string{roles["Owner"].ID}}, admin.Token).
		expect(t, http.StatusForbidden)
	call(t, http.MethodPut, base+"/members/"+owner.ID+"/roles", map[string]any{"role_ids": []string{}}, admin.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, base+"/members/"+owner.ID, nil, admin.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, base, nil, admin.Token).expect(t, http.StatusForbidden)

	var helper role
	call(t, http.MethodPost, base+"/roles", map[string]any{"name": "Helper", "permissions": []string{"members.invite"}}, admin.Token).
		expect(t, http.StatusCreated).decode(t, &helper)
	plain := join(t, o, admin, helper.ID)
	call(t, http.MethodDelete, base+"/members/"+plain.ID, nil, admin.Token).expect(t, http.StatusNoContent)
}

func TestOrganizationKeepsAnOwner(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	base := "/api/core/orgs/" + o.ID

	call(t, http.MethodPut, base+"/members/"+owner.ID+"/roles", map[string]any{"role_ids": []string{roles["Member"].ID}}, owner.Token).
		expect(t, http.StatusConflict)
	call(t, http.MethodDelete, base+"/members/"+owner.ID, nil, owner.Token).expect(t, http.StatusConflict)

	successor := join(t, o, owner, roles["Owner"].ID)
	call(t, http.MethodDelete, base+"/members/"+owner.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodGet, base, nil, owner.Token).expect(t, http.StatusNotFound)
	if p := permissionsOf(t, o, successor); !p.Owner {
		t.Errorf("successor permissions = %+v, want owner", p)
	}

	call(t, http.MethodDelete, base, nil, successor.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodGet, base, nil, successor.Token).expect(t, http.StatusNotFound)
}

func TestPermissionCatalogIsLabeled(t *testing.T) {
	u := newUser(t)
	var catalog []struct {
		Key         string `json:"key"`
		Label       string `json:"label"`
		Description string `json:"description"`
	}
	call(t, http.MethodGet, "/api/core/permissions", nil, u.Token).expect(t, http.StatusOK).decode(t, &catalog)
	if len(catalog) == 0 {
		t.Fatal("empty permission catalog")
	}
	for _, p := range catalog {
		if p.Key == "" || p.Label == "" || p.Description == "" {
			t.Errorf("permission = %+v", p)
		}
	}
}

func TestUnits(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	var got struct {
		Units string `json:"units"`
	}
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &got)
	if got.Units != "metric" {
		t.Errorf("new organization units = %q, want metric", got.Units)
	}
	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID, map[string]string{"units": "furlongs"}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID, map[string]string{"units": "imperial"}, owner.Token).
		expect(t, http.StatusOK).decode(t, &got)
	if got.Units != "imperial" {
		t.Errorf("units after update = %q, want imperial", got.Units)
	}
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)
	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID, map[string]string{"units": "metric"}, member.Token).expect(t, http.StatusForbidden)

	call(t, http.MethodPut, "/api/core/users/@me/units", map[string]string{"units": "metric"}, member.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": "Sam", "last_name": "Lee"}, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodPut, "/api/core/users/@me/units", map[string]string{"units": "parsecs"}, member.Token).expect(t, http.StatusBadRequest)
	var me struct {
		Units *string `json:"units"`
	}
	call(t, http.MethodPut, "/api/core/users/@me/units", map[string]string{"units": "metric"}, member.Token).
		expect(t, http.StatusOK).decode(t, &me)
	if me.Units == nil || *me.Units != "metric" {
		t.Errorf("user units = %v, want metric", me.Units)
	}
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": "Sam", "last_name": "Lee-Park"}, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodPut, "/api/core/users/@me/units", map[string]any{"units": nil}, member.Token).
		expect(t, http.StatusOK).decode(t, &me)
	if me.Units != nil {
		t.Errorf("user units after clearing = %v, want null", *me.Units)
	}
}
