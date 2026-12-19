package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

type apiKey struct {
	ID         string     `json:"id"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	RevokedBy  *string    `json:"revoked_by"`
	CreatedBy  *string    `json:"created_by"`
}

type device struct {
	ID         string     `json:"id"`
	OrgID      string     `json:"org_id"`
	VehicleID  string     `json:"vehicle_id"`
	Name       string     `json:"name"`
	DisabledAt *time.Time `json:"disabled_at"`
	CreatedBy  *string    `json:"created_by"`
	UpdatedBy  *string    `json:"updated_by"`
	Keys       []apiKey   `json:"keys"`
}

func devicesPath(o org, v vehicle) string {
	return vehiclesPath(o) + "/" + v.ID + "/devices"
}

func createDevice(t *testing.T, o org, v vehicle, u user, name string) (device, string) {
	t.Helper()
	var created struct {
		Device device `json:"device"`
		APIKey string `json:"api_key"`
	}
	r := call(t, http.MethodPost, devicesPath(o, v), map[string]string{"name": name}, u.Token).expect(t, http.StatusCreated)
	assertNoSecrets(t, r)
	r.decode(t, &created)
	return created.Device, created.APIKey
}

func exchange(t *testing.T, key string) response {
	t.Helper()
	return call(t, http.MethodPost, "/api/auth/token", map[string]string{"api_key": key}, "")
}

func deviceToken(t *testing.T, key string) string {
	t.Helper()
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
	}
	exchange(t, key).expect(t, http.StatusOK).decode(t, &token)
	if token.TokenType != "Bearer" || token.ExpiresIn != 900 {
		t.Errorf("token response = %+v", token)
	}
	return token.AccessToken
}

func TestDeviceKeyExchange(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")

	d, key := createDevice(t, o, v, owner, " TCM 26 ")
	if !strings.HasPrefix(d.ID, "ent_") || d.OrgID != o.ID || d.VehicleID != v.ID || d.Name != "TCM 26" || !is(d.CreatedBy, owner.ID) {
		t.Errorf("created device = %+v", d)
	}
	if len(d.Keys) != 1 || !strings.HasPrefix(key, d.Keys[0].ID+".") || !strings.HasPrefix(key, "mpk_") {
		t.Fatalf("created device keys = %+v, api key %q", d.Keys, key)
	}

	token := deviceToken(t, key)
	claims := claimsOf(t, token)
	if claims["sub"] != d.ID || claims["type"] != "device" || claims["iss"] != "https://mapache-development.racing" {
		t.Errorf("device token claims = %v", claims)
	}
	if _, ok := claims["sid"]; ok {
		t.Errorf("device token has a session: %v", claims)
	}
	if n := countEvents(t, `entity_id = $1 AND event = 'login_succeeded' AND method = 'api_key'`, d.ID); n != 1 {
		t.Errorf("device has %d api key login events, want 1", n)
	}

	call(t, http.MethodGet, vehiclesPath(o), nil, token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, devicesPath(o, v), map[string]string{"name": "Sneaky"}, token).expect(t, http.StatusNotFound)

	var devices []device
	call(t, http.MethodGet, devicesPath(o, v), nil, owner.Token).expect(t, http.StatusOK).decode(t, &devices)
	if len(devices) != 1 || devices[0].Keys[0].LastUsedAt == nil {
		t.Errorf("devices after exchange = %+v, want the key marked used", devices)
	}
}

func TestDeviceKeyRejected(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	d, key := createDevice(t, o, v, owner, "TCM")

	keyID, _, _ := strings.Cut(key, ".")
	for _, bad := range []string{"garbage", "mpk_x.y", keyID + ".wrong", strings.TrimPrefix(key, "mpk_")} {
		exchange(t, bad).expect(t, http.StatusUnauthorized)
	}
	call(t, http.MethodPost, "/api/auth/token", map[string]string{}, "").expect(t, http.StatusBadRequest)

	var issued struct {
		Key    apiKey `json:"key"`
		APIKey string `json:"api_key"`
	}
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/keys", nil, owner.Token).expect(t, http.StatusCreated).decode(t, &issued)
	var revoked device
	call(t, http.MethodDelete, devicesPath(o, v)+"/"+d.ID+"/keys/"+keyID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &revoked)
	for _, k := range revoked.Keys {
		if k.ID == keyID && (k.RevokedAt == nil || !is(k.RevokedBy, owner.ID)) {
			t.Errorf("revoked key = %+v", k)
		}
	}
	exchange(t, key).expect(t, http.StatusUnauthorized)
	deviceToken(t, issued.APIKey)

	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/disable", nil, owner.Token).expect(t, http.StatusOK)
	exchange(t, issued.APIKey).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/enable", nil, owner.Token).expect(t, http.StatusOK)
	deviceToken(t, issued.APIKey)

	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/keys", map[string]string{"expires_at": time.Now().Add(-time.Hour).Format(time.RFC3339)}, owner.Token).
		expect(t, http.StatusBadRequest)
	var expiring struct {
		Key    apiKey `json:"key"`
		APIKey string `json:"api_key"`
	}
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/keys", map[string]string{"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &expiring)
	deviceToken(t, expiring.APIKey)
	if _, err := db.Exec(`UPDATE auth.api_keys SET expires_at = now() - interval '1 second' WHERE id = $1`, expiring.Key.ID); err != nil {
		t.Fatal(err)
	}
	exchange(t, expiring.APIKey).expect(t, http.StatusUnauthorized)
}

func TestDeviceAccess(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	admin := join(t, o, owner, roles["Admin"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	outsider := newUser(t)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	other := createVehicle(t, o, owner, "GR25", "gr25")

	d, _ := createDevice(t, o, v, admin, "TCM")
	call(t, http.MethodPost, devicesPath(o, v), map[string]string{"name": "tcm"}, owner.Token).expect(t, http.StatusConflict)
	createDevice(t, o, other, owner, "TCM")
	call(t, http.MethodPost, devicesPath(o, v), map[string]string{"name": "  "}, owner.Token).expect(t, http.StatusBadRequest)

	call(t, http.MethodGet, devicesPath(o, v), nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, devicesPath(o, v), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, devicesPath(o, v), map[string]string{"name": "Logger"}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/keys", nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/disable", nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, devicesPath(o, other)+"/"+d.ID+"/keys", nil, owner.Token).expect(t, http.StatusNotFound)

	var renamed device
	call(t, http.MethodPatch, devicesPath(o, v)+"/"+d.ID, map[string]string{"name": "TCM 26"}, owner.Token).expect(t, http.StatusOK).decode(t, &renamed)
	if renamed.Name != "TCM 26" || !is(renamed.UpdatedBy, owner.ID) {
		t.Errorf("renamed device = %+v", renamed)
	}

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, devicesPath(o, v), map[string]string{"name": "Logger"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/keys", nil, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, devicesPath(o, v)+"/"+d.ID+"/disable", nil, owner.Token).expect(t, http.StatusOK)
}

func TestDeletingOrganizationShutsOffDevices(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	d, key := createDevice(t, o, v, owner, "TCM")
	deviceToken(t, key)

	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	exchange(t, key).expect(t, http.StatusUnauthorized)
	var disabled bool
	if err := db.QueryRow(`SELECT disabled_at IS NOT NULL FROM auth.entities WHERE id = $1`, d.ID).Scan(&disabled); err != nil {
		t.Fatal(err)
	}
	if !disabled {
		t.Errorf("device %s is still enabled after its organization was deleted", d.ID)
	}
}
