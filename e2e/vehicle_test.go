package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

type vehicle struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedBy   *string    `json:"created_by"`
}

func vehiclesPath(o org) string {
	return "/api/core/orgs/" + o.ID + "/vehicles"
}

func createVehicle(t *testing.T, o org, u user, name, slug string) vehicle {
	t.Helper()
	var v vehicle
	call(t, http.MethodPost, vehiclesPath(o), map[string]string{"name": name, "slug": slug}, u.Token).
		expect(t, http.StatusCreated).decode(t, &v)
	return v
}

func defaultVehicleOf(t *testing.T, o org, u user) *string {
	t.Helper()
	var got struct {
		DefaultVehicleID *string `json:"default_vehicle_id"`
	}
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID, nil, u.Token).expect(t, http.StatusOK).decode(t, &got)
	return got.DefaultVehicleID
}

func TestCreateVehicle(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)

	var v vehicle
	call(t, http.MethodPost, vehiclesPath(o), map[string]string{"name": " GR26 ", "slug": "GR26", "description": "2026 season car"}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &v)
	if !strings.HasPrefix(v.ID, "veh_") || v.OrgID != o.ID || v.Slug != "gr26" || v.Name != "GR26" || v.Description != "2026 season car" {
		t.Errorf("created vehicle = %+v", v)
	}
	if v.CreatedBy == nil || *v.CreatedBy != owner.ID || v.ArchivedAt != nil {
		t.Errorf("created vehicle = %+v, want created by the owner and active", v)
	}

	call(t, http.MethodPost, vehiclesPath(o), map[string]string{"name": "Again", "slug": "gr26"}, owner.Token).expect(t, http.StatusConflict)
	otherOwner := newUser(t)
	createVehicle(t, createOrg(t, otherOwner), otherOwner, "GR26", "gr26")
	invalid := []map[string]string{
		{"name": "GR26"},
		{"slug": "gr27"},
		{"name": "GR27", "slug": "x"},
		{"name": "GR27", "slug": "gr 27"},
		{"name": "   ", "slug": "gr27"},
		{"name": "GR27", "slug": "gr27", "description": strings.Repeat("a", 501)},
	}
	for _, body := range invalid {
		call(t, http.MethodPost, vehiclesPath(o), body, owner.Token).expect(t, http.StatusBadRequest)
	}
}

func TestVehicleAccess(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	admin := join(t, o, owner, roles["Admin"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	outsider := newUser(t)

	v := createVehicle(t, o, admin, "GR26", "gr26")
	call(t, http.MethodPost, vehiclesPath(o), map[string]string{"name": "GR27", "slug": "gr27"}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPatch, vehiclesPath(o)+"/"+v.ID, map[string]string{"name": "Mine"}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, member.Token).expect(t, http.StatusForbidden)

	var list []vehicle
	call(t, http.MethodGet, vehiclesPath(o), nil, member.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].ID != v.ID {
		t.Errorf("member sees %+v, want the one vehicle", list)
	}
	call(t, http.MethodGet, vehiclesPath(o)+"/"+v.ID, nil, member.Token).expect(t, http.StatusOK)

	call(t, http.MethodGet, vehiclesPath(o), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, vehiclesPath(o)+"/"+v.ID, nil, outsider.Token).expect(t, http.StatusNotFound)

	theirs := createOrg(t, outsider)
	call(t, http.MethodGet, vehiclesPath(theirs)+"/"+v.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPatch, vehiclesPath(theirs)+"/"+v.ID, map[string]string{"name": "Stolen"}, outsider.Token).expect(t, http.StatusNotFound)
}

func TestUpdateAndArchiveVehicle(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	gr25 := createVehicle(t, o, owner, "GR25", "gr25")
	gr26 := createVehicle(t, o, owner, "GR26", "gr26")

	var v vehicle
	call(t, http.MethodPatch, vehiclesPath(o)+"/"+gr26.ID, map[string]string{"slug": "gr26-ev", "description": "Electric"}, owner.Token).
		expect(t, http.StatusOK).decode(t, &v)
	if v.Slug != "gr26-ev" || v.Name != "GR26" || v.Description != "Electric" {
		t.Errorf("updated vehicle = %+v", v)
	}
	call(t, http.MethodPatch, vehiclesPath(o)+"/"+gr26.ID, map[string]string{"slug": "gr25"}, owner.Token).expect(t, http.StatusConflict)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+gr26.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK).decode(t, &v)
	if v.ArchivedAt == nil {
		t.Fatal("vehicle not archived")
	}
	call(t, http.MethodPost, vehiclesPath(o)+"/"+gr26.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPatch, vehiclesPath(o)+"/"+gr26.ID, map[string]string{"name": "Renamed"}, owner.Token).expect(t, http.StatusConflict)

	var list []vehicle
	call(t, http.MethodGet, vehiclesPath(o), nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 2 || list[0].ID != gr25.ID || list[1].ID != gr26.ID {
		t.Errorf("list = %+v, want the active vehicle before the archived one", list)
	}

	call(t, http.MethodPost, vehiclesPath(o)+"/"+gr26.ID+"/unarchive", nil, owner.Token).expect(t, http.StatusOK).decode(t, &v)
	if v.ArchivedAt != nil {
		t.Error("vehicle still archived")
	}
	call(t, http.MethodPatch, vehiclesPath(o)+"/"+gr26.ID, map[string]string{"name": "Renamed"}, owner.Token).expect(t, http.StatusOK)
}

func TestDefaultVehicle(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)
	gr25 := createVehicle(t, o, owner, "GR25", "gr25")
	gr26 := createVehicle(t, o, owner, "GR26", "gr26")
	setDefault := func(id string, u user) response {
		return call(t, http.MethodPatch, "/api/core/orgs/"+o.ID, map[string]string{"default_vehicle_id": id}, u.Token)
	}

	if got := defaultVehicleOf(t, o, owner); got != nil {
		t.Fatalf("new org default = %q, want none", *got)
	}
	setDefault(gr26.ID, owner).expect(t, http.StatusOK)
	if got := defaultVehicleOf(t, o, member); got == nil || *got != gr26.ID {
		t.Fatalf("default = %v, want %s", got, gr26.ID)
	}
	setDefault(gr25.ID, member).expect(t, http.StatusForbidden)

	other := newUser(t)
	theirs := createVehicle(t, createOrg(t, other), other, "Theirs", "theirs")
	setDefault(theirs.ID, owner).expect(t, http.StatusBadRequest)
	setDefault("veh_missing", owner).expect(t, http.StatusBadRequest)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+gr26.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	if got := defaultVehicleOf(t, o, owner); got != nil {
		t.Errorf("default after archiving it = %q, want cleared", *got)
	}
	setDefault(gr26.ID, owner).expect(t, http.StatusBadRequest)

	setDefault(gr25.ID, owner).expect(t, http.StatusOK)
	setDefault("", owner).expect(t, http.StatusOK)
	if got := defaultVehicleOf(t, o, owner); got != nil {
		t.Errorf("default after clearing = %q, want none", *got)
	}
}
