package e2e

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

type dashboard struct {
	ID                string          `json:"id"`
	OrgID             string          `json:"org_id"`
	Scope             string          `json:"scope"`
	OwnerID           *string         `json:"owner_id"`
	Title             string          `json:"title"`
	ForkedFrom        *string         `json:"forked_from"`
	ForkedFromVersion *int            `json:"forked_from_version"`
	ArchivedAt        *time.Time      `json:"archived_at"`
	CreatedBy         *string         `json:"created_by"`
	UpdatedBy         *string         `json:"updated_by"`
	Version           int             `json:"version"`
	DocSchema         int             `json:"doc_schema"`
	Message           string          `json:"message"`
	Doc               json.RawMessage `json:"doc"`
}

func dashboardsPath(o org) string {
	return "/api/core/orgs/" + o.ID + "/dashboards"
}

func layout(title string) map[string]any {
	return map[string]any{"title": title, "widgets": []any{}}
}

func createDashboard(t *testing.T, o org, u user, title string) dashboard {
	t.Helper()
	var d dashboard
	call(t, http.MethodPost, dashboardsPath(o), map[string]any{"title": title, "doc": layout(title), "doc_schema": 1}, u.Token).
		expect(t, http.StatusCreated).decode(t, &d)
	return d
}

func saveVersion(t *testing.T, o org, u user, dashboardID string, base int, doc map[string]any) response {
	t.Helper()
	return call(t, http.MethodPost, dashboardsPath(o)+"/"+dashboardID+"/versions",
		map[string]any{"doc": doc, "doc_schema": 1, "base_version": base}, u.Token)
}

func docTitle(t *testing.T, d dashboard) string {
	t.Helper()
	var doc struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(d.Doc, &doc); err != nil {
		t.Fatalf("decode doc %s: %v", d.Doc, err)
	}
	return doc.Title
}

func TestCreateAndSaveDashboard(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)

	d := createDashboard(t, o, owner, " Driver review ")
	if !strings.HasPrefix(d.ID, "dsh_") || d.Scope != "personal" || !is(d.OwnerID, owner.ID) || d.Title != "Driver review" {
		t.Errorf("created dashboard = %+v", d)
	}
	if d.Version != 1 || d.DocSchema != 1 || docTitle(t, d) != " Driver review " || d.ForkedFrom != nil {
		t.Errorf("created dashboard version = %d, doc = %s, forked_from = %v", d.Version, d.Doc, d.ForkedFrom)
	}

	var saved dashboard
	saveVersion(t, o, owner, d.ID, 1, layout("Second")).expect(t, http.StatusOK).decode(t, &saved)
	if saved.ID != d.ID || saved.Version != 2 || docTitle(t, saved) != "Second" {
		t.Errorf("after save = %+v, doc = %s", saved, saved.Doc)
	}
	saveVersion(t, o, owner, d.ID, 1, layout("From a stale tab")).expect(t, http.StatusConflict)

	var first dashboard
	call(t, http.MethodGet, dashboardsPath(o)+"/"+d.ID+"/versions/1", nil, owner.Token).expect(t, http.StatusOK).decode(t, &first)
	if first.Version != 1 || docTitle(t, first) != " Driver review " {
		t.Errorf("version 1 = %d with doc %s, want the original", first.Version, first.Doc)
	}
	call(t, http.MethodGet, dashboardsPath(o)+"/"+d.ID+"/versions/9", nil, owner.Token).expect(t, http.StatusNotFound)

	var versions []struct {
		Version int `json:"version"`
	}
	call(t, http.MethodGet, dashboardsPath(o)+"/"+d.ID+"/versions", nil, owner.Token).expect(t, http.StatusOK).decode(t, &versions)
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Errorf("versions = %+v, want newest first", versions)
	}

	invalid := []map[string]any{
		{"doc": layout("x"), "doc_schema": 1},
		{"title": "x", "doc_schema": 1},
		{"title": "x", "doc": []any{}, "doc_schema": 1},
		{"title": "x", "doc": "text", "doc_schema": 1},
		{"title": "x", "doc": layout("x")},
		{"title": "   ", "doc": layout("x"), "doc_schema": 1},
		{"title": "x", "doc": map[string]any{"pad": strings.Repeat("a", 300<<10)}, "doc_schema": 1},
	}
	for _, body := range invalid {
		call(t, http.MethodPost, dashboardsPath(o), body, owner.Token).expect(t, http.StatusBadRequest)
	}
}

func TestPersonalDashboardsArePrivate(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	teammate := join(t, o, owner, rolesOf(t, o, owner)["Admin"].ID)
	outsider := newUser(t)

	mine := createDashboard(t, o, owner, "Mine")
	theirs := createDashboard(t, o, teammate, "Theirs")

	var list []dashboard
	call(t, http.MethodGet, dashboardsPath(o), nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].ID != mine.ID || list[0].Version != 1 || list[0].Doc != nil {
		t.Errorf("owner's list = %+v, want only their dashboard without its doc", list)
	}

	for _, path := range []string{"", "/versions", "/versions/1"} {
		call(t, http.MethodGet, dashboardsPath(o)+"/"+theirs.ID+path, nil, owner.Token).expect(t, http.StatusNotFound)
	}
	saveVersion(t, o, owner, theirs.ID, 1, layout("Hijack")).expect(t, http.StatusNotFound)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+theirs.ID, map[string]string{"title": "Hijack"}, owner.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+theirs.ID+"/publish", nil, owner.Token).expect(t, http.StatusNotFound)

	call(t, http.MethodGet, dashboardsPath(o), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, dashboardsPath(o)+"/"+mine.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
	elsewhere := createOrg(t, outsider)
	call(t, http.MethodGet, dashboardsPath(elsewhere)+"/"+mine.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
}

func TestEditingATemplateMakesAPersonalCopy(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)

	source := createDashboard(t, o, owner, "Driver review")
	var template dashboard
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", nil, owner.Token).expect(t, http.StatusCreated).decode(t, &template)
	if template.ID == source.ID || template.Scope != "template" || template.OwnerID != nil || !is(template.CreatedBy, owner.ID) {
		t.Errorf("template = %+v", template)
	}
	if template.Version != 1 || docTitle(t, template) != "Driver review" || template.Title != "Driver review" {
		t.Errorf("template version = %d, title = %q, doc = %s", template.Version, template.Title, template.Doc)
	}
	call(t, http.MethodGet, dashboardsPath(o)+"/"+source.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &source)
	if !is(source.ForkedFrom, template.ID) || source.ForkedFromVersion == nil || *source.ForkedFromVersion != 1 {
		t.Errorf("source forked_from = %v@%v, want the template it was published to", source.ForkedFrom, source.ForkedFromVersion)
	}

	var seen dashboard
	call(t, http.MethodGet, dashboardsPath(o)+"/"+template.ID, nil, member.Token).expect(t, http.StatusOK).decode(t, &seen)
	if seen.ID != template.ID {
		t.Errorf("member reads %+v, want the template", seen)
	}

	var copied dashboard
	saveVersion(t, o, member, template.ID, 1, layout("My review")).expect(t, http.StatusCreated).decode(t, &copied)
	if copied.ID == template.ID || copied.Scope != "personal" || !is(copied.OwnerID, member.ID) || copied.Title != "Driver review" {
		t.Errorf("copy = %+v", copied)
	}
	if !is(copied.ForkedFrom, template.ID) || copied.ForkedFromVersion == nil || *copied.ForkedFromVersion != 1 || copied.Version != 1 || docTitle(t, copied) != "My review" {
		t.Errorf("copy forked_from = %v@%v, version %d, doc %s", copied.ForkedFrom, copied.ForkedFromVersion, copied.Version, copied.Doc)
	}
	call(t, http.MethodGet, dashboardsPath(o)+"/"+template.ID, nil, member.Token).expect(t, http.StatusOK).decode(t, &seen)
	if seen.Version != 1 || docTitle(t, seen) != "Driver review" {
		t.Errorf("template changed to version %d with doc %s, want untouched", seen.Version, seen.Doc)
	}

	saveVersion(t, o, owner, template.ID, 1, layout("Publisher edits")).expect(t, http.StatusCreated)
	saveVersion(t, o, member, template.ID, 2, layout("Unknown base")).expect(t, http.StatusBadRequest)

	var list []dashboard
	call(t, http.MethodGet, dashboardsPath(o), nil, member.Token).expect(t, http.StatusOK).decode(t, &list)
	ids := make([]string, len(list))
	for i, d := range list {
		ids[i] = d.ID
	}
	if len(list) != 2 || !slices.Contains(ids, template.ID) || !slices.Contains(ids, copied.ID) {
		t.Errorf("member's list = %v, want the template and their copy", ids)
	}
}

func TestRepublishingATemplate(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	if !slices.Contains(roles["Admin"].Permissions, "templates.manage") {
		t.Errorf("admin permissions = %v, want templates.manage", roles["Admin"].Permissions)
	}
	admin := join(t, o, owner, roles["Admin"].ID)
	member := join(t, o, owner, roles["Member"].ID)

	source := createDashboard(t, o, member, "Bench")
	var template dashboard
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", nil, member.Token).expect(t, http.StatusCreated).decode(t, &template)

	saveVersion(t, o, member, source.ID, 1, layout("Bench v2")).expect(t, http.StatusOK)
	var updated dashboard
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", map[string]string{"template_id": template.ID}, member.Token).
		expect(t, http.StatusOK).decode(t, &updated)
	if updated.ID != template.ID || updated.Version != 2 || docTitle(t, updated) != "Bench v2" {
		t.Errorf("republished template = %+v, doc %s", updated, updated.Doc)
	}

	other := join(t, o, owner, roles["Member"].ID)
	otherSource := createDashboard(t, o, other, "Not mine")
	call(t, http.MethodPost, dashboardsPath(o)+"/"+otherSource.ID+"/publish", map[string]string{"template_id": template.ID}, other.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+template.ID, map[string]string{"title": "Renamed"}, other.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+template.ID+"/archive", nil, other.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+template.ID+"/publish", nil, member.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", map[string]string{"template_id": otherSource.ID}, member.Token).expect(t, http.StatusNotFound)

	var renamed dashboard
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+template.ID, map[string]string{"title": "Bench test"}, admin.Token).expect(t, http.StatusOK).decode(t, &renamed)
	if renamed.Title != "Bench test" || !is(renamed.UpdatedBy, admin.ID) {
		t.Errorf("renamed template = %+v", renamed)
	}
}

func TestArchivedDashboardsRejectChanges(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	d := createDashboard(t, o, owner, "Old")

	var archived dashboard
	call(t, http.MethodPost, dashboardsPath(o)+"/"+d.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK).decode(t, &archived)
	if archived.ArchivedAt == nil {
		t.Fatal("dashboard not archived")
	}
	saveVersion(t, o, owner, d.ID, 1, layout("Nope")).expect(t, http.StatusConflict)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+d.ID, map[string]string{"title": "Nope"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+d.ID+"/publish", nil, owner.Token).expect(t, http.StatusConflict)

	call(t, http.MethodPost, dashboardsPath(o)+"/"+d.ID+"/unarchive", nil, owner.Token).expect(t, http.StatusOK)
	saveVersion(t, o, owner, d.ID, 1, layout("Back")).expect(t, http.StatusOK)
}

func TestCopyCatchesUpWithItsTemplate(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)

	source := createDashboard(t, o, owner, "Review")
	var template, copied, caughtUp dashboard
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", nil, owner.Token).expect(t, http.StatusCreated).decode(t, &template)
	saveVersion(t, o, member, template.ID, 1, layout("Mine")).expect(t, http.StatusCreated).decode(t, &copied)
	saveVersion(t, o, owner, source.ID, 1, layout("Review v2")).expect(t, http.StatusOK)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", map[string]string{"template_id": template.ID}, owner.Token).expect(t, http.StatusOK)

	save := func(id string, base, from int) response {
		return call(t, http.MethodPost, dashboardsPath(o)+"/"+id+"/versions",
			map[string]any{"doc": layout("Review v2"), "doc_schema": 1, "base_version": base, "forked_from_version": from}, member.Token)
	}
	save(copied.ID, 1, 3).expect(t, http.StatusBadRequest)
	save(copied.ID, 1, 2).expect(t, http.StatusOK).decode(t, &caughtUp)
	if caughtUp.Version != 2 || caughtUp.ForkedFromVersion == nil || *caughtUp.ForkedFromVersion != 2 {
		t.Errorf("copy = version %d from template version %v, want 2 from 2", caughtUp.Version, caughtUp.ForkedFromVersion)
	}
	own := createDashboard(t, o, member, "From scratch")
	save(own.ID, 1, 1).expect(t, http.StatusBadRequest)
}

func TestSavedViews(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	teammate := join(t, o, owner, rolesOf(t, o, owner)["Admin"].ID)
	outsider := newUser(t)
	path := "/api/core/orgs/" + o.ID + "/saved-views"
	d := createDashboard(t, o, owner, "Review")
	state := map[string]any{"v": 1, "domain": "elapsed"}

	type savedView struct {
		ID          string         `json:"id"`
		DashboardID *string        `json:"dashboard_id"`
		Name        string         `json:"name"`
		State       map[string]any `json:"state"`
	}
	var anywhere, scoped savedView
	call(t, http.MethodPost, path, map[string]any{"name": " Laps 7 and 12 ", "state": state}, owner.Token).expect(t, http.StatusCreated).decode(t, &anywhere)
	if !strings.HasPrefix(anywhere.ID, "svw_") || anywhere.Name != "Laps 7 and 12" || anywhere.DashboardID != nil || anywhere.State["domain"] != "elapsed" {
		t.Errorf("saved view = %+v", anywhere)
	}
	call(t, http.MethodPost, path, map[string]any{"name": "Laps 7 and 12", "state": state}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, path, map[string]any{"name": "Laps 7 and 12", "state": state, "dashboard_id": d.ID}, owner.Token).expect(t, http.StatusCreated).decode(t, &scoped)
	if !is(scoped.DashboardID, d.ID) {
		t.Errorf("scoped view = %+v, want it on %s", scoped, d.ID)
	}
	call(t, http.MethodPost, path, map[string]any{"name": "x", "state": state, "dashboard_id": d.ID}, teammate.Token).expect(t, http.StatusNotFound)
	for _, body := range []map[string]any{{"name": "x"}, {"name": "x", "state": []any{}}, {"name": " ", "state": state}, {"name": "x", "state": map[string]any{"pad": strings.Repeat("a", 65<<10)}}} {
		call(t, http.MethodPost, path, body, owner.Token).expect(t, http.StatusBadRequest)
	}

	var mine, theirs []savedView
	call(t, http.MethodGet, path, nil, owner.Token).expect(t, http.StatusOK).decode(t, &mine)
	call(t, http.MethodGet, path, nil, teammate.Token).expect(t, http.StatusOK).decode(t, &theirs)
	if len(mine) != 2 || len(theirs) != 0 {
		t.Errorf("owner sees %d views and a teammate %d, want 2 and 0", len(mine), len(theirs))
	}
	call(t, http.MethodGet, path, nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodDelete, path+"/"+anywhere.ID, nil, teammate.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodDelete, path+"/"+anywhere.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodDelete, path+"/"+anywhere.ID, nil, owner.Token).expect(t, http.StatusNotFound)
}

func TestShareLinksPinAVersion(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)
	outsider := newUser(t)
	d := createDashboard(t, o, owner, "Review")
	create := dashboardsPath(o) + "/" + d.ID + "/share-links"
	state := map[string]any{"v": 1}

	type shareLink struct {
		dashboard
		DashboardID      string         `json:"dashboard_id"`
		DashboardVersion int            `json:"dashboard_version"`
		State            map[string]any `json:"state"`
	}
	var link, opened shareLink
	call(t, http.MethodPost, create, map[string]any{"version": 1, "state": state}, owner.Token).expect(t, http.StatusCreated).decode(t, &link)
	saveVersion(t, o, owner, d.ID, 1, layout("Changed since")).expect(t, http.StatusOK)

	path := "/api/core/orgs/" + o.ID + "/share-links/" + link.ID
	call(t, http.MethodGet, path, nil, member.Token).expect(t, http.StatusOK).decode(t, &opened)
	if !strings.HasPrefix(link.ID, "shl_") || opened.DashboardID != d.ID || opened.DashboardVersion != 1 || opened.Title != "Review" || docTitle(t, opened.dashboard) != "Review" || opened.State["v"] != 1.0 {
		t.Errorf("opened link = %+v with doc %s, want version 1 as it was", opened, opened.Doc)
	}
	call(t, http.MethodGet, dashboardsPath(o)+"/"+d.ID, nil, member.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, path, nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, create, map[string]any{"version": 1, "state": state}, member.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, create, map[string]any{"version": 9, "state": state}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, create, map[string]any{"version": 1}, owner.Token).expect(t, http.StatusBadRequest)
}

func TestPublishRefusesAVersionNotSeen(t *testing.T) {
	first := newUser(t)
	o := createOrg(t, first)
	second := join(t, o, first, rolesOf(t, o, first)["Admin"].ID)

	source := createDashboard(t, o, first, "Review")
	var template, copied, published dashboard
	call(t, http.MethodPost, dashboardsPath(o)+"/"+source.ID+"/publish", nil, first.Token).expect(t, http.StatusCreated).decode(t, &template)
	saveVersion(t, o, second, template.ID, 1, layout("Second")).expect(t, http.StatusCreated).decode(t, &copied)
	saveVersion(t, o, first, source.ID, 1, layout("First")).expect(t, http.StatusOK)

	publish := func(id string, body map[string]any, u user) response {
		body["template_id"] = template.ID
		return call(t, http.MethodPost, dashboardsPath(o)+"/"+id+"/publish", body, u.Token)
	}
	publish(source.ID, map[string]any{}, first).expect(t, http.StatusOK)
	publish(copied.ID, map[string]any{}, second).expect(t, http.StatusConflict)
	publish(copied.ID, map[string]any{"base_version": 1}, second).expect(t, http.StatusConflict)

	call(t, http.MethodGet, dashboardsPath(o)+"/"+template.ID, nil, second.Token).expect(t, http.StatusOK).decode(t, &published)
	if published.Version != 2 || docTitle(t, published) != "First" {
		t.Errorf("template = version %d with %s, want the first admin's version 2", published.Version, published.Doc)
	}
	publish(copied.ID, map[string]any{"base_version": 2}, second).expect(t, http.StatusOK).decode(t, &published)
	if published.Version != 3 || docTitle(t, published) != "Second" {
		t.Errorf("template = version %d with %s, want version 3 after confirming", published.Version, published.Doc)
	}

	unrelated := createDashboard(t, o, second, "Unrelated")
	publish(unrelated.ID, map[string]any{}, second).expect(t, http.StatusConflict)
	publish(unrelated.ID, map[string]any{"base_version": 3}, second).expect(t, http.StatusOK)
}
