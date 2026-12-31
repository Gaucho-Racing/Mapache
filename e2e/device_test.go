package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type apiKey struct {
	ID         string     `json:"id"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	RevokedBy  *string    `json:"revoked_by"`
	CreatedBy  *string    `json:"created_by"`
}

type connection struct {
	DeviceID         string     `json:"device_id"`
	DeviceName       string     `json:"device_name"`
	DeviceKind       string     `json:"device_kind"`
	DeviceDisabledAt *time.Time `json:"device_disabled_at"`
	VehicleID        string     `json:"vehicle_id"`
	Key              apiKey     `json:"key"`
	KafkaEnabledAt   *time.Time `json:"kafka_enabled_at"`
	CreatedBy        *string    `json:"created_by"`
}

type device struct {
	ID          string       `json:"id"`
	OrgID       string       `json:"org_id"`
	Kind        string       `json:"kind"`
	Name        string       `json:"name"`
	HardwareID  *string      `json:"hardware_id"`
	DisabledAt  *time.Time   `json:"disabled_at"`
	CreatedBy   *string      `json:"created_by"`
	UpdatedBy   *string      `json:"updated_by"`
	Connections []connection `json:"connections"`
}

type connectedKey struct {
	Connection connection `json:"connection"`
	APIKey     string     `json:"api_key"`
}

func devicesPath(o org) string {
	return "/api/core/orgs/" + o.ID + "/devices"
}

func connectionPath(o org, v vehicle, d device) string {
	return vehiclesPath(o) + "/" + v.ID + "/devices/" + d.ID
}

func createDevice(t *testing.T, o org, u user, name string) device {
	t.Helper()
	var d device
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "custom", "name": name}, u.Token).expect(t, http.StatusCreated).decode(t, &d)
	return d
}

func createMobileDevice(t *testing.T, o org, u user, name, hardwareID string) device {
	t.Helper()
	return createHardwareDevice(t, o, u, "mobile", name, hardwareID)
}

func createHardwareDevice(t *testing.T, o org, u user, kind, name, hardwareID string) device {
	t.Helper()
	var d device
	body := map[string]string{"kind": kind, "name": name, "hardware_id": hardwareID}
	call(t, http.MethodPost, devicesPath(o), body, u.Token).expect(t, http.StatusCreated).decode(t, &d)
	return d
}

func connect(t *testing.T, o org, v vehicle, d device, u user) connectedKey {
	t.Helper()
	var c connectedKey
	r := call(t, http.MethodPut, connectionPath(o, v, d), nil, u.Token).expect(t, http.StatusCreated)
	assertNoSecrets(t, r)
	r.decode(t, &c)
	return c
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

func TestDeviceConnectsToVehicles(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	gr26 := createVehicle(t, o, owner, "GR26", "gr26")
	gr25 := createVehicle(t, o, owner, "GR25", "gr25")

	d := createDevice(t, o, owner, " Pit phone ")
	if !strings.HasPrefix(d.ID, "ent_") || d.OrgID != o.ID || d.Name != "Pit phone" || d.Kind != "custom" || !is(d.CreatedBy, owner.ID) || len(d.Connections) != 0 {
		t.Errorf("created device = %+v", d)
	}
	var email string
	if err := db.QueryRow(`SELECT email FROM auth.entities WHERE id = $1`, d.ID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != d.ID+"@devices.mapache-development.racing" {
		t.Errorf("device email = %q", email)
	}

	c26 := connect(t, o, gr26, d, owner)
	c25 := connect(t, o, gr25, d, owner)
	if c26.Connection.VehicleID != gr26.ID || c26.Connection.DeviceName != "Pit phone" || c26.Connection.DeviceKind != "custom" || !strings.HasPrefix(c26.APIKey, c26.Connection.Key.ID+".") {
		t.Errorf("connection = %+v", c26)
	}
	if c26.Connection.Key.ID == c25.Connection.Key.ID {
		t.Error("two vehicles share an upload key")
	}
	call(t, http.MethodPut, connectionPath(o, gr26, d), nil, owner.Token).expect(t, http.StatusConflict)

	token := deviceToken(t, c26.APIKey)
	claims := claimsOf(t, token)
	if claims["sub"] != d.ID || claims["type"] != "device" || claims["key"] != c26.Connection.Key.ID || claims["iss"] != "https://mapache-development.racing" {
		t.Errorf("device token claims = %v", claims)
	}
	if _, ok := claims["sid"]; ok {
		t.Errorf("device token has a session: %v", claims)
	}
	if claimsOf(t, deviceToken(t, c25.APIKey))["key"] != c25.Connection.Key.ID {
		t.Error("gr25 key exchanged for a token naming another key")
	}
	if n := countEvents(t, `entity_id = $1 AND event = 'login_succeeded' AND method = 'api_key'`, d.ID); n != 2 {
		t.Errorf("device has %d api key login events, want 2", n)
	}
	call(t, http.MethodGet, vehiclesPath(o), nil, token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "custom", "name": "Sneaky"}, token).expect(t, http.StatusNotFound)

	var listed []device
	call(t, http.MethodGet, devicesPath(o), nil, owner.Token).expect(t, http.StatusOK).decode(t, &listed)
	if len(listed) != 1 || len(listed[0].Connections) != 2 || listed[0].Connections[0].Key.LastUsedAt == nil {
		t.Errorf("devices = %+v, want one device with two used connections", listed)
	}
	var onCar []connection
	call(t, http.MethodGet, vehiclesPath(o)+"/"+gr25.ID+"/devices", nil, owner.Token).expect(t, http.StatusOK).decode(t, &onCar)
	if len(onCar) != 1 || onCar[0].DeviceID != d.ID || onCar[0].Key.ID != c25.Connection.Key.ID {
		t.Errorf("gr25 devices = %+v", onCar)
	}
}

func TestDeviceKeysAreRevoked(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	gr26 := createVehicle(t, o, owner, "GR26", "gr26")
	gr25 := createVehicle(t, o, owner, "GR25", "gr25")
	d := createDevice(t, o, owner, "TCM")
	c26 := connect(t, o, gr26, d, owner)
	c25 := connect(t, o, gr25, d, owner)

	keyID, _, _ := strings.Cut(c26.APIKey, ".")
	for _, bad := range []string{"garbage", "mpk_x.y", keyID + ".wrong", strings.TrimPrefix(c26.APIKey, "mpk_")} {
		exchange(t, bad).expect(t, http.StatusUnauthorized)
	}
	call(t, http.MethodPost, "/api/auth/token", map[string]string{}, "").expect(t, http.StatusBadRequest)

	var rotated connectedKey
	call(t, http.MethodPost, connectionPath(o, gr26, d)+"/key", nil, owner.Token).expect(t, http.StatusOK).decode(t, &rotated)
	if rotated.Connection.Key.ID == keyID {
		t.Fatal("rotating kept the same key")
	}
	exchange(t, c26.APIKey).expect(t, http.StatusUnauthorized)
	deviceToken(t, rotated.APIKey)
	deviceToken(t, c25.APIKey)

	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/disable", nil, owner.Token).expect(t, http.StatusOK)
	exchange(t, rotated.APIKey).expect(t, http.StatusForbidden)
	exchange(t, c25.APIKey).expect(t, http.StatusForbidden)
	var enabled device
	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/enable", nil, owner.Token).expect(t, http.StatusOK).decode(t, &enabled)
	if enabled.DisabledAt != nil || !is(enabled.UpdatedBy, owner.ID) {
		t.Errorf("enabled device = %+v", enabled)
	}
	deviceToken(t, rotated.APIKey)

	call(t, http.MethodDelete, connectionPath(o, gr26, d), nil, owner.Token).expect(t, http.StatusNoContent)
	exchange(t, rotated.APIKey).expect(t, http.StatusUnauthorized)
	deviceToken(t, c25.APIKey)
	call(t, http.MethodDelete, connectionPath(o, gr26, d), nil, owner.Token).expect(t, http.StatusNotFound)
	reconnected := connect(t, o, gr26, d, owner)
	deviceToken(t, reconnected.APIKey)

	if _, err := db.Exec(`UPDATE auth.api_keys SET expires_at = now() - interval '1 second' WHERE id = $1`, reconnected.Connection.Key.ID); err != nil {
		t.Fatal(err)
	}
	exchange(t, reconnected.APIKey).expect(t, http.StatusUnauthorized)
}

func TestDeviceAccess(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	admin := join(t, o, owner, roles["Admin"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	outsider := newUser(t)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	otherOwner := newUser(t)
	otherOrg := createOrg(t, otherOwner)
	otherVehicle := createVehicle(t, otherOrg, otherOwner, "GR26", "gr26")

	d := createDevice(t, o, admin, "TCM")
	connect(t, o, v, d, admin)
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "custom", "name": "tcm"}, owner.Token).expect(t, http.StatusConflict)
	createDevice(t, otherOrg, otherOwner, "TCM")
	for _, body := range []map[string]string{
		{"kind": "custom", "name": "  "},
		{"name": "Logger"},
		{"kind": "robot", "name": "Logger"},
		{"kind": "mobile", "name": "Pit phone"},
		{"kind": "tcm", "name": "TCM 27"},
	} {
		call(t, http.MethodPost, devicesPath(o), body, owner.Token).expect(t, http.StatusBadRequest)
	}

	call(t, http.MethodGet, devicesPath(o), nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, vehiclesPath(o)+"/"+v.ID+"/devices", nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, devicesPath(o), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "custom", "name": "Logger"}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/disable", nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, connectionPath(o, v, d)+"/key", nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, connectionPath(o, v, d), nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPut, connectionPath(otherOrg, otherVehicle, d), nil, otherOwner.Token).expect(t, http.StatusNotFound)

	var renamed device
	call(t, http.MethodPatch, devicesPath(o)+"/"+d.ID, map[string]string{"name": "TCM 26"}, owner.Token).expect(t, http.StatusOK).decode(t, &renamed)
	if renamed.Name != "TCM 26" || !is(renamed.UpdatedBy, owner.ID) || len(renamed.Connections) != 1 {
		t.Errorf("renamed device = %+v", renamed)
	}

	phone := createDevice(t, o, owner, "Phone")
	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPut, connectionPath(o, v, phone), nil, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, connectionPath(o, v, d)+"/key", nil, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodDelete, connectionPath(o, v, d), nil, owner.Token).expect(t, http.StatusNoContent)
}

func TestDeletingOrganizationShutsOffDevices(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	d := createDevice(t, o, owner, "TCM")
	c := connect(t, o, v, d, owner)
	deviceToken(t, c.APIKey)

	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	exchange(t, c.APIKey).expect(t, http.StatusUnauthorized)
	var disabled bool
	if err := db.QueryRow(`SELECT disabled_at IS NOT NULL FROM auth.entities WHERE id = $1`, d.ID).Scan(&disabled); err != nil {
		t.Fatal(err)
	}
	if !disabled {
		t.Errorf("device %s is still enabled after its organization was deleted", d.ID)
	}
}

func TestDisconnectAllDevices(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	member := join(t, o, owner, roles["Member"].ID)
	gr26 := createVehicle(t, o, owner, "GR26", "gr26")
	gr25 := createVehicle(t, o, owner, "GR25", "gr25")
	tcm := createDevice(t, o, owner, "TCM")
	phone := createDevice(t, o, owner, "Phone")
	tcm26 := connect(t, o, gr26, tcm, owner)
	phone26 := connect(t, o, gr26, phone, owner)
	tcm25 := connect(t, o, gr25, tcm, owner)
	path := vehiclesPath(o) + "/" + gr26.ID + "/devices"

	call(t, http.MethodDelete, path, nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, path, nil, newUser(t).Token).expect(t, http.StatusNotFound)

	var out struct {
		Disconnected int `json:"disconnected"`
	}
	call(t, http.MethodDelete, path, nil, owner.Token).expect(t, http.StatusOK).decode(t, &out)
	if out.Disconnected != 2 {
		t.Errorf("disconnected = %d, want 2", out.Disconnected)
	}
	exchange(t, tcm26.APIKey).expect(t, http.StatusUnauthorized)
	exchange(t, phone26.APIKey).expect(t, http.StatusUnauthorized)
	deviceToken(t, tcm25.APIKey)

	var onCar []connection
	call(t, http.MethodGet, path, nil, owner.Token).expect(t, http.StatusOK).decode(t, &onCar)
	if len(onCar) != 0 {
		t.Errorf("gr26 devices after disconnecting all = %+v", onCar)
	}
	call(t, http.MethodDelete, path, nil, owner.Token).expect(t, http.StatusOK).decode(t, &out)
	if out.Disconnected != 0 {
		t.Errorf("second disconnect = %d, want 0", out.Disconnected)
	}

	call(t, http.MethodPost, vehiclesPath(o)+"/"+gr25.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodDelete, vehiclesPath(o)+"/"+gr25.ID+"/devices", nil, owner.Token).expect(t, http.StatusOK)
	exchange(t, tcm25.APIKey).expect(t, http.StatusUnauthorized)
}

func TestMobileDeviceRegistration(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	member := join(t, o, owner, rolesOf(t, o, owner)["Member"].ID)

	phone := createMobileDevice(t, o, owner, "Pit phone", "ios:AAAA-1111")
	if phone.Kind != "mobile" || phone.HardwareID == nil || *phone.HardwareID != "ios:AAAA-1111" || len(phone.Connections) != 0 {
		t.Errorf("created phone = %+v", phone)
	}

	var listed []device
	call(t, http.MethodGet, devicesPath(o), nil, member.Token).expect(t, http.StatusOK).decode(t, &listed)
	if len(listed) != 1 || listed[0].ID != phone.ID || listed[0].HardwareID == nil || *listed[0].HardwareID != "ios:AAAA-1111" {
		t.Errorf("listed devices = %+v", listed)
	}

	logger := createDevice(t, o, owner, "Logger")
	if logger.HardwareID != nil {
		t.Errorf("custom device hardware_id = %q, want null", *logger.HardwareID)
	}

	for name, body := range map[string]map[string]string{
		"mobile without hardware_id":     {"kind": "mobile", "name": "No id"},
		"mobile with blank hardware":     {"kind": "mobile", "name": "Blank", "hardware_id": "  "},
		"mobile with oversized hardware": {"kind": "mobile", "name": "Long", "hardware_id": strings.Repeat("x", 201)},
		"custom with hardware_id":        {"kind": "custom", "name": "Laptop", "hardware_id": "android:abc"},
		"tcm":                            {"kind": "tcm", "name": "TCM 27"},
		"tcm with hardware_id":           {"kind": "tcm", "name": "TCM 28", "hardware_id": "tcm-1"},
	} {
		if r := call(t, http.MethodPost, devicesPath(o), body, owner.Token); r.Status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400; body: %s", name, r.Status, r.Body)
		}
	}
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "mobile", "name": "Member phone", "hardware_id": "ios:MEMBER"}, member.Token).
		expect(t, http.StatusForbidden)
	call(t, http.MethodPatch, devicesPath(o)+"/"+phone.ID, map[string]string{"hardware_id": "ios:OTHER"}, owner.Token).
		expect(t, http.StatusBadRequest)

	var taken struct {
		Message string  `json:"message"`
		Device  *device `json:"device"`
	}
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "mobile", "name": "Second try", "hardware_id": "ios:AAAA-1111"}, owner.Token).
		expect(t, http.StatusConflict).decode(t, &taken)
	if taken.Device == nil || taken.Device.ID != phone.ID || taken.Device.Name != "Pit phone" {
		t.Errorf("duplicate hardware conflict carried device %+v, want %s", taken.Device, phone.ID)
	}
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "mobile", "name": "Pit phone", "hardware_id": "ios:AAAA-1111"}, owner.Token).
		expect(t, http.StatusConflict)

	call(t, http.MethodPost, devicesPath(o)+"/"+phone.ID+"/disable", nil, owner.Token).expect(t, http.StatusOK)
	taken.Device = nil
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "mobile", "name": "After disable", "hardware_id": "ios:AAAA-1111"}, owner.Token).
		expect(t, http.StatusConflict).decode(t, &taken)
	if taken.Device == nil || taken.Device.ID != phone.ID || taken.Device.DisabledAt == nil {
		t.Errorf("disabled duplicate conflict carried device %+v, want the disabled %s", taken.Device, phone.ID)
	}
	call(t, http.MethodPost, devicesPath(o)+"/"+phone.ID+"/enable", nil, owner.Token).expect(t, http.StatusOK)

	var nameClash struct {
		Device *device `json:"device"`
	}
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "mobile", "name": "pit phone", "hardware_id": "ios:BBBB-2222"}, owner.Token).
		expect(t, http.StatusConflict).decode(t, &nameClash)
	if nameClash.Device != nil {
		t.Errorf("name conflict carried device %+v, want none", nameClash.Device)
	}

	otherOwner := newUser(t)
	otherOrg := createOrg(t, otherOwner)
	elsewhere := createMobileDevice(t, otherOrg, otherOwner, "Pit phone", "ios:AAAA-1111")
	if elsewhere.ID == phone.ID {
		t.Errorf("the same hardware in another organization reused device %s", phone.ID)
	}
}

func TestWingestDeviceRegistration(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")

	pc := createHardwareDevice(t, o, owner, "wingest", "Sim rig", "  win:4C4C4544-0042  ")
	if pc.Kind != "wingest" || pc.HardwareID == nil || *pc.HardwareID != "win:4C4C4544-0042" || len(pc.Connections) != 0 {
		t.Errorf("created wingest device = %+v", pc)
	}

	for name, body := range map[string]map[string]string{
		"wingest without hardware_id":     {"kind": "wingest", "name": "No id"},
		"wingest with blank hardware":     {"kind": "wingest", "name": "Blank", "hardware_id": "  "},
		"wingest with oversized hardware": {"kind": "wingest", "name": "Long", "hardware_id": strings.Repeat("x", 201)},
	} {
		if r := call(t, http.MethodPost, devicesPath(o), body, owner.Token); r.Status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400; body: %s", name, r.Status, r.Body)
		}
	}

	msg := call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "custom", "name": "Laptop", "hardware_id": "win:LAPTOP"}, owner.Token).
		expect(t, http.StatusBadRequest).message(t)
	if msg != "hardware_id is only for mobile and wingest devices" {
		t.Errorf("custom with hardware_id message = %q", msg)
	}

	var taken struct {
		Message string  `json:"message"`
		Device  *device `json:"device"`
	}
	call(t, http.MethodPost, devicesPath(o), map[string]string{"kind": "wingest", "name": "Second try", "hardware_id": "win:4C4C4544-0042"}, owner.Token).
		expect(t, http.StatusConflict).decode(t, &taken)
	if taken.Device == nil || taken.Device.ID != pc.ID || taken.Device.Kind != "wingest" || taken.Device.Name != "Sim rig" {
		t.Errorf("duplicate hardware conflict carried device %+v, want %s", taken.Device, pc.ID)
	}

	var listed []device
	call(t, http.MethodGet, devicesPath(o), nil, owner.Token).expect(t, http.StatusOK).decode(t, &listed)
	if len(listed) != 1 || listed[0].ID != pc.ID {
		t.Errorf("listed devices after a duplicate registration = %+v, want only %s", listed, pc.ID)
	}

	c := connect(t, o, v, pc, owner)
	if c.Connection.DeviceKind != "wingest" {
		t.Errorf("connection device kind = %q, want wingest", c.Connection.DeviceKind)
	}
	deviceToken(t, c.APIKey)
}

func TestMobileDeviceUploadsOverMQTTWithItsKey(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	phone := createMobileDevice(t, o, owner, "Pit phone", "android:8f3a2b1c")
	c := connect(t, o, v, phone, owner)
	if c.Connection.DeviceKind != "mobile" {
		t.Errorf("connection device kind = %q, want mobile", c.Connection.DeviceKind)
	}

	client := connectMQTT(t, c.APIKey)
	ts := sessionStart.UnixMicro()
	gps := []sig{
		{Name: "phone.gps.latitude", TS: ts, Value: 34.4140},
		{Name: "phone.gps.longitude", TS: ts, Value: -119.8489},
		{Name: "phone.gps.speed", TS: ts, Value: 3.2},
		{Name: "phone.gps.accuracy", TS: ts, Value: 4.5},
	}
	if _, err := client.publishSignals(t, keyIDOf(c.APIKey), gps, ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if n := storedSignals(t, v, len(gps)); n != len(gps) {
		t.Fatalf("stored = %d, want %d", n, len(gps))
	}
	rows := queryClickHouse(t, fmt.Sprintf(
		"SELECT DISTINCT org_id, device_id, uploader_id FROM signal WHERE vehicle_id = '%s'", v.ID))
	if len(rows) != 1 || rows[0]["org_id"] != o.ID || rows[0]["device_id"] != phone.ID || rows[0]["uploader_id"] != phone.ID {
		t.Errorf("attribution = %v, want org %s and device %s", rows, o.ID, phone.ID)
	}
}
