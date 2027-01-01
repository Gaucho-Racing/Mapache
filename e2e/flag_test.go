package e2e

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

const debugFlag = "web.debug"

func flagsOf(t *testing.T, path string, u user) []string {
	t.Helper()
	var view struct {
		Flags []string `json:"flags"`
	}
	call(t, http.MethodGet, path, nil, u.Token).expect(t, http.StatusOK).decode(t, &view)
	return view.Flags
}

func hasDebug(t *testing.T, path string, u user) bool {
	t.Helper()
	return slices.Contains(flagsOf(t, path, u), debugFlag)
}

func TestFeatureFlags(t *testing.T) {
	owner, outsider := newUser(t), newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner)
	orgFlags := "/api/core/orgs/" + o.ID + "/flags"

	if hasDebug(t, "/api/core/flags", owner) || hasDebug(t, orgFlags, member) {
		t.Fatal("web.debug is on before any target was added")
	}

	postForm(t, "/admin/flags/"+debugFlag+"/targets", url.Values{"target": {outsider.Email}}).expect(t, http.StatusSeeOther)
	if !hasDebug(t, "/api/core/flags", outsider) {
		t.Error("email target does not see web.debug")
	}
	if hasDebug(t, "/api/core/flags", owner) {
		t.Error("untargeted user sees web.debug")
	}

	postForm(t, "/admin/flags/"+debugFlag+"/targets", url.Values{"target": {o.Slug}}).expect(t, http.StatusSeeOther)
	for _, u := range []user{owner, member} {
		if !hasDebug(t, orgFlags, u) {
			t.Errorf("member %s does not see web.debug in the targeted org", u.Email)
		}
	}
	if hasDebug(t, "/api/core/flags", member) {
		t.Error("org target applies outside the org")
	}
	call(t, http.MethodGet, orgFlags, nil, outsider.Token).expect(t, http.StatusNotFound)

	postForm(t, "/admin/flags/"+debugFlag+"/targets", url.Values{"target": {"not-an-org"}}).expect(t, http.StatusBadRequest)
	postForm(t, "/admin/flags/nope.flag/targets", url.Values{"target": {outsider.Email}}).expect(t, http.StatusNotFound)

	postForm(t, "/admin/flags/"+debugFlag+"/targets/remove", url.Values{"org_id": {o.ID}}).expect(t, http.StatusSeeOther)
	postForm(t, "/admin/flags/"+debugFlag+"/targets/remove", url.Values{"email": {outsider.Email}}).expect(t, http.StatusSeeOther)
	if hasDebug(t, orgFlags, member) || hasDebug(t, "/api/core/flags", outsider) {
		t.Error("web.debug still on after removing its targets")
	}

	t.Cleanup(func() {
		postForm(t, "/admin/flags/"+debugFlag+"/everyone", url.Values{"everyone": {"off"}})
	})
	postForm(t, "/admin/flags/"+debugFlag+"/everyone", url.Values{"everyone": {"on"}}).expect(t, http.StatusSeeOther)
	if !hasDebug(t, "/api/core/flags", outsider) {
		t.Error("everyone flag is not on for an untargeted user")
	}
}
