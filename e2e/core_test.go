package e2e

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"testing"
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

func invite(t *testing.T, o org, inviter user, email string, roleIDs ...string) string {
	t.Helper()
	var created struct {
		Token string `json:"token"`
	}
	r := call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": email, "role_ids": roleIDs}, inviter.Token).
		expect(t, http.StatusCreated)
	r.decode(t, &created)
	if created.Token == "" {
		t.Fatal("invite response has no token")
	}
	return created.Token
}

// join adds a fresh user to the organization through an invite.
func join(t *testing.T, o org, inviter user, roleIDs ...string) user {
	t.Helper()
	u := newUser(t)
	token := invite(t, o, inviter, u.Email, roleIDs...)
	call(t, http.MethodPost, "/api/core/invites/accept", map[string]string{"token": token}, u.Token).expect(t, http.StatusOK)
	return u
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
	call(t, http.MethodPut, "/api/core/users/@me", map[string]any{"first_name": "Alex", "last_name": "Rivera", "avatar_url": "ftp://x"}, u.Token).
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
	token := invite(t, o, owner, invitee.Email, memberRole.ID)
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": invitee.Email}, owner.Token).
		expect(t, http.StatusConflict)

	var pending []struct {
		Email string `json:"email"`
	}
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/invites", nil, owner.Token).expect(t, http.StatusOK).decode(t, &pending)
	if len(pending) != 1 || pending[0].Email != invitee.Email {
		t.Errorf("pending invites = %+v, want one for %s", pending, invitee.Email)
	}

	call(t, http.MethodPost, "/api/core/invites/accept", map[string]string{"token": token + "x"}, invitee.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, "/api/core/invites/accept", map[string]string{"token": token}, invitee.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, "/api/core/invites/accept", map[string]string{"token": token}, invitee.Token).expect(t, http.StatusBadRequest)

	var members []member
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/members", nil, invitee.Token).expect(t, http.StatusOK).decode(t, &members)
	i := slices.IndexFunc(members, func(m member) bool { return m.EntityID == invitee.ID })
	if i < 0 || members[i].Email != invitee.Email || members[i].FirstName == nil || *members[i].FirstName != "Jordan" ||
		len(members[i].Roles) != 1 || members[i].Roles[0].ID != memberRole.ID {
		t.Fatalf("members = %+v, want the invitee with their profile and the Member role", members)
	}
	if p := permissionsOf(t, o, invitee); p.Owner || len(p.Permissions) != 0 {
		t.Errorf("invitee permissions = %+v, want none", p)
	}
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": newEmail()}, invitee.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/invites", map[string]any{"email": invitee.Email}, owner.Token).expect(t, http.StatusConflict)
}

func TestRevokedInviteCannotBeAccepted(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	invitee := newUser(t)
	token := invite(t, o, owner, invitee.Email)

	var pending []struct {
		ID string `json:"id"`
	}
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/invites", nil, owner.Token).expect(t, http.StatusOK).decode(t, &pending)
	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/invites/"+pending[0].ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodPost, "/api/core/invites/accept", map[string]string{"token": token}, invitee.Token).expect(t, http.StatusBadRequest)
	invite(t, o, owner, invitee.Email)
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
