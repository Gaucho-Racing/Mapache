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
	ID         string          `json:"id"`
	OrgID      string          `json:"org_id"`
	Title      string          `json:"title"`
	Restricted bool            `json:"restricted"`
	ArchivedAt *time.Time      `json:"archived_at"`
	CreatedBy  *string         `json:"created_by"`
	UpdatedBy  *string         `json:"updated_by"`
	Version    int             `json:"version"`
	DocSchema  int             `json:"doc_schema"`
	Message    string          `json:"message"`
	Doc        json.RawMessage `json:"doc"`
	Editors    []string        `json:"editors"`
	CanEdit    bool            `json:"can_edit"`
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
	if !strings.HasPrefix(d.ID, "dsh_") || d.Title != "Driver review" || !is(d.CreatedBy, owner.ID) || d.Restricted || !d.CanEdit {
		t.Errorf("created dashboard = %+v", d)
	}
	if d.Version != 1 || d.DocSchema != 1 || docTitle(t, d) != " Driver review " {
		t.Errorf("created dashboard version = %d, doc = %s", d.Version, d.Doc)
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
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+d.ID, map[string]any{}, owner.Token).expect(t, http.StatusBadRequest)
}

func TestDashboardsAreSharedWithTheOrg(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)
	outsider := newUser(t)

	d := createDashboard(t, o, owner, "Shared")

	var list []dashboard
	call(t, http.MethodGet, dashboardsPath(o), nil, member.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].ID != d.ID || list[0].Version != 1 || docTitle(t, list[0]) != "Shared" || !list[0].CanEdit {
		t.Errorf("member's list = %+v, want the owner's dashboard with its doc", list)
	}

	var saved dashboard
	saveVersion(t, o, member, d.ID, 1, layout("Member edit")).expect(t, http.StatusOK).decode(t, &saved)
	if saved.Version != 2 || !is(saved.UpdatedBy, member.ID) {
		t.Errorf("member's save = %+v", saved)
	}
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+d.ID, map[string]string{"title": "Renamed"}, member.Token).expect(t, http.StatusOK)

	call(t, http.MethodGet, dashboardsPath(o), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, dashboardsPath(o)+"/"+d.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
	elsewhere := createOrg(t, outsider)
	call(t, http.MethodGet, dashboardsPath(elsewhere)+"/"+d.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
	saveVersion(t, o, outsider, d.ID, 2, layout("Hijack")).expect(t, http.StatusNotFound)
}

func TestRestrictedDashboards(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	if !slices.Contains(roles["Admin"].Permissions, "dashboards.manage") {
		t.Errorf("admin permissions = %v, want dashboards.manage", roles["Admin"].Permissions)
	}
	creator := join(t, o, owner, roles["Member"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	admin := join(t, o, owner, roles["Admin"].ID)

	d := createDashboard(t, o, creator, "Pit wall")
	restrict := func(u user, on bool) response {
		return call(t, http.MethodPatch, dashboardsPath(o)+"/"+d.ID, map[string]bool{"restricted": on}, u.Token)
	}
	restrict(member, true).expect(t, http.StatusForbidden)

	var restricted dashboard
	restrict(creator, true).expect(t, http.StatusOK).decode(t, &restricted)
	if !restricted.Restricted || !restricted.CanEdit {
		t.Errorf("after restricting = %+v", restricted)
	}

	var seen dashboard
	call(t, http.MethodGet, dashboardsPath(o)+"/"+d.ID, nil, member.Token).expect(t, http.StatusOK).decode(t, &seen)
	if seen.CanEdit {
		t.Error("member can edit a restricted dashboard, want read-only")
	}
	saveVersion(t, o, member, d.ID, 1, layout("Nope")).expect(t, http.StatusForbidden)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+d.ID, map[string]string{"title": "Nope"}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+d.ID+"/archive", nil, member.Token).expect(t, http.StatusForbidden)
	restrict(member, false).expect(t, http.StatusForbidden)

	saveVersion(t, o, admin, d.ID, 1, layout("Admin edit")).expect(t, http.StatusOK)
	saveVersion(t, o, creator, d.ID, 2, layout("Creator edit")).expect(t, http.StatusOK)

	restrict(admin, false).expect(t, http.StatusOK)
	saveVersion(t, o, member, d.ID, 3, layout("Open again")).expect(t, http.StatusOK)
}

func TestDashboardEditors(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	creator := join(t, o, owner, roles["Member"].ID)
	editor := join(t, o, owner, roles["Member"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	admin := join(t, o, owner, roles["Admin"].ID)
	outsider := newUser(t)

	d := createDashboard(t, o, creator, "Pit wall")
	path := dashboardsPath(o) + "/" + d.ID
	share := func(u user, body map[string]any) response {
		return call(t, http.MethodPatch, path, body, u.Token)
	}

	share(member, map[string]any{"editors": []string{member.ID}}).expect(t, http.StatusForbidden)
	share(creator, map[string]any{"editors": []string{outsider.ID}}).expect(t, http.StatusBadRequest)
	viewer := join(t, o, owner)
	share(creator, map[string]any{"editors": []string{viewer.ID}}).expect(t, http.StatusBadRequest)

	var shared dashboard
	share(creator, map[string]any{"restricted": true, "editors": []string{editor.ID, editor.ID}}).
		expect(t, http.StatusOK).decode(t, &shared)
	if !shared.Restricted || !slices.Equal(shared.Editors, []string{editor.ID}) {
		t.Errorf("after sharing = %+v, want restricted with one editor", shared)
	}

	var seen dashboard
	call(t, http.MethodGet, path, nil, editor.Token).expect(t, http.StatusOK).decode(t, &seen)
	if !seen.CanEdit {
		t.Error("editor cannot edit the restricted dashboard")
	}
	saveVersion(t, o, editor, d.ID, 1, layout("Editor edit")).expect(t, http.StatusOK)
	saveVersion(t, o, member, d.ID, 2, layout("Nope")).expect(t, http.StatusForbidden)
	share(editor, map[string]any{"editors": []string{editor.ID, member.ID}}).expect(t, http.StatusForbidden)
	share(editor, map[string]any{"restricted": false}).expect(t, http.StatusForbidden)

	var list []dashboard
	call(t, http.MethodGet, dashboardsPath(o), nil, member.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || !slices.Equal(list[0].Editors, []string{editor.ID}) || list[0].CanEdit {
		t.Errorf("member's list = %+v, want one read-only dashboard listing the editor", list)
	}

	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/members/"+editor.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodGet, path, nil, creator.Token).expect(t, http.StatusOK).decode(t, &seen)
	if len(seen.Editors) != 0 {
		t.Errorf("editors after the editor left = %v, want none", seen.Editors)
	}

	share(admin, map[string]any{"editors": []string{member.ID}}).expect(t, http.StatusOK)
	saveVersion(t, o, member, d.ID, 2, layout("Member edit")).expect(t, http.StatusOK)
	share(creator, map[string]any{"editors": []string{}}).expect(t, http.StatusOK).decode(t, &seen)
	if len(seen.Editors) != 0 {
		t.Errorf("editors after clearing = %v, want none", seen.Editors)
	}
	saveVersion(t, o, member, d.ID, 3, layout("Nope")).expect(t, http.StatusForbidden)
}

func TestDashboardPermissions(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	if !slices.Contains(roles["Member"].Permissions, "dashboards.create") {
		t.Errorf("member permissions = %v, want dashboards.create", roles["Member"].Permissions)
	}
	var managerRole role
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/roles", map[string]any{"name": "Dashboard lead", "permissions": []string{"dashboards.manage"}}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &managerRole)
	creator := join(t, o, owner, roles["Member"].ID)
	manager := join(t, o, owner, managerRole.ID)
	viewer := join(t, o, owner)

	call(t, http.MethodPost, dashboardsPath(o), map[string]any{"title": "Mine", "doc": layout("x"), "doc_schema": 1}, viewer.Token).
		expect(t, http.StatusForbidden)

	open := createDashboard(t, o, creator, "Open")
	var seen dashboard
	call(t, http.MethodGet, dashboardsPath(o)+"/"+open.ID, nil, viewer.Token).expect(t, http.StatusOK).decode(t, &seen)
	if seen.CanEdit {
		t.Error("a member without dashboards.create can edit, want read-only")
	}
	saveVersion(t, o, viewer, open.ID, 1, layout("Nope")).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+open.ID+"/archive", nil, viewer.Token).expect(t, http.StatusForbidden)

	locked := createDashboard(t, o, creator, "Locked")
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+locked.ID, map[string]any{"restricted": true}, creator.Token).expect(t, http.StatusOK)
	createDashboard(t, o, manager, "Manager's own")
	saveVersion(t, o, manager, locked.ID, 1, layout("Manager edit")).expect(t, http.StatusOK)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+locked.ID, map[string]any{"editors": []string{manager.ID}}, manager.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+locked.ID+"/archive", nil, manager.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, dashboardsPath(o)+"/"+locked.ID+"/unarchive", nil, manager.Token).expect(t, http.StatusOK)

	call(t, http.MethodPut, "/api/core/orgs/"+o.ID+"/members/"+creator.ID+"/roles", map[string]any{"role_ids": []string{}}, owner.Token).
		expect(t, http.StatusOK)
	saveVersion(t, o, creator, locked.ID, 2, layout("Nope")).expect(t, http.StatusForbidden)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+locked.ID, map[string]any{"restricted": false}, creator.Token).expect(t, http.StatusForbidden)

	editor := join(t, o, owner, roles["Member"].ID)
	other := join(t, o, owner, roles["Member"].ID)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+locked.ID, map[string]any{"editors": []string{editor.ID}}, manager.Token).expect(t, http.StatusOK)
	call(t, http.MethodPut, "/api/core/orgs/"+o.ID+"/members/"+editor.ID+"/roles", map[string]any{"role_ids": []string{}}, owner.Token).
		expect(t, http.StatusOK)
	saveVersion(t, o, editor, locked.ID, 2, layout("Nope")).expect(t, http.StatusForbidden)
	call(t, http.MethodPatch, dashboardsPath(o)+"/"+locked.ID, map[string]any{"editors": []string{editor.ID, other.ID}}, manager.Token).
		expect(t, http.StatusOK)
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

	var list []dashboard
	call(t, http.MethodGet, dashboardsPath(o), nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].ArchivedAt == nil {
		t.Errorf("list = %+v, want the archived dashboard", list)
	}

	call(t, http.MethodPost, dashboardsPath(o)+"/"+d.ID+"/unarchive", nil, owner.Token).expect(t, http.StatusOK)
	saveVersion(t, o, owner, d.ID, 1, layout("Back")).expect(t, http.StatusOK)
}
