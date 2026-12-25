package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eclipse/paho.golang/paho"
)

var mqttAddr = envOr("E2E_MQTT_ADDR", "localhost:11883")

type mqttReport struct {
	Message      string `json:"message"`
	RetryAfterMs int64  `json:"retry_after_ms"`
	UploadID     string `json:"upload_id"`
	Accepted     int    `json:"accepted"`
	Rejected     int    `json:"rejected"`
	Kind         string `json:"kind"`
	Errors       []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	} `json:"errors"`
}

type mqttClient struct {
	*paho.Client
	received chan *paho.Publish
}

func dialMQTT(t *testing.T, username, password, clientID string) (*mqttClient, error) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", mqttAddr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial mqtt: %v", err)
	}
	c := &mqttClient{received: make(chan *paho.Publish, 100)}
	c.Client = paho.NewClient(paho.ClientConfig{
		Conn: conn,
		OnPublishReceived: []func(paho.PublishReceived) (bool, error){func(pr paho.PublishReceived) (bool, error) {
			c.received <- pr.Packet
			return true, nil
		}},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = c.Connect(ctx, &paho.Connect{
		ClientID:     clientID,
		Username:     username,
		UsernameFlag: true,
		Password:     []byte(password),
		PasswordFlag: true,
		KeepAlive:    30,
		CleanStart:   true,
	})
	if err != nil {
		conn.Close()
		return nil, err
	}
	t.Cleanup(func() { _ = c.Disconnect(&paho.Disconnect{}) })
	return c, nil
}

func connectMQTT(t *testing.T, key string) *mqttClient {
	t.Helper()
	keyID, _, _ := strings.Cut(key, ".")
	c, err := dialMQTT(t, keyID, key, keyID+"-"+newSlug())
	if err != nil {
		t.Fatalf("connect mqtt: %v", err)
	}
	return c
}

func (c *mqttClient) publishSignals(t *testing.T, keyID string, signals any, correlation string) (*paho.PublishResponse, error) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"signals": signals})
	if err != nil {
		t.Fatal(err)
	}
	return c.publishRaw(t, "ingest/"+keyID+"/signals", payload, correlation)
}

func (c *mqttClient) publishRaw(t *testing.T, topic string, payload []byte, correlation string) (*paho.PublishResponse, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p := &paho.Publish{Topic: topic, QoS: 1, Payload: payload}
	if correlation != "" {
		p.Properties = &paho.PublishProperties{CorrelationData: []byte(correlation)}
	}
	return c.Publish(ctx, p)
}

func (c *mqttClient) subscribe(t *testing.T, filter string) byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ack, err := c.Subscribe(ctx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: filter, QoS: 1}}})
	if ack == nil || len(ack.Reasons) != 1 {
		t.Fatalf("subscribe %s: %v", filter, err)
	}
	return ack.Reasons[0]
}

func (c *mqttClient) nextReport(t *testing.T) (mqttReport, *paho.Publish) {
	t.Helper()
	select {
	case p := <-c.received:
		var r mqttReport
		if err := json.Unmarshal(p.Payload, &r); err != nil {
			t.Fatalf("decode report %s: %v", p.Payload, err)
		}
		return r, p
	case <-time.After(10 * time.Second):
		t.Fatal("no report on the errors topic")
	}
	return mqttReport{}, nil
}

func (c *mqttClient) expectNoReport(t *testing.T, wait time.Duration) {
	t.Helper()
	select {
	case p := <-c.received:
		t.Fatalf("unexpected report: %s", p.Payload)
	case <-time.After(wait):
	}
}

// storedSignals counts the distinct readings a vehicle has, polling until it
// reaches want or ten seconds pass, since broker inserts happen after the publish returns.
func storedSignals(t *testing.T, v vehicle, want int) int {
	t.Helper()
	return storedSignalsWithin(t, v, want, 10*time.Second)
}

func storedSignalsWithin(t *testing.T, v vehicle, want int, wait time.Duration) int {
	t.Helper()
	n := 0
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		rows := queryClickHouse(t, fmt.Sprintf("SELECT toString(uniqExact(name, ts)) AS n FROM signal WHERE vehicle_id = '%s'", v.ID))
		n, _ = strconv.Atoi(rows[0]["n"].(string))
		if n >= want {
			return n
		}
	}
	return n
}

// expectNoSignals waits past several consumer flushes, then checks nothing landed.
func expectNoSignals(t *testing.T, v vehicle) {
	t.Helper()
	time.Sleep(time.Second)
	rows := queryClickHouse(t, fmt.Sprintf("SELECT toString(count()) AS n FROM signal WHERE vehicle_id = '%s'", v.ID))
	if rows[0]["n"] != "0" {
		t.Errorf("vehicle %s has %v signals, want none", v.ID, rows[0]["n"])
	}
}

func keyIDOf(key string) string {
	id, _, _ := strings.Cut(key, ".")
	return id
}

func TestMQTTPublishStoresAttributedSignals(t *testing.T) {
	o, v, d, c, _ := connectedDevice(t)
	client := connectMQTT(t, c.APIKey)

	if _, err := client.publishSignals(t, keyIDOf(c.APIKey), readings(3, "inverter.motor_temp"), ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if n := storedSignals(t, v, 3); n != 3 {
		t.Fatalf("stored = %d, want 3", n)
	}
	rows := queryClickHouse(t, fmt.Sprintf(
		"SELECT DISTINCT org_id, device_id, uploader_id, upload_id FROM signal WHERE vehicle_id = '%s'", v.ID))
	if len(rows) != 1 {
		t.Fatalf("attribution rows = %v", rows)
	}
	r := rows[0]
	if r["org_id"] != o.ID || r["device_id"] != d.ID || r["uploader_id"] != d.ID || !strings.HasPrefix(r["upload_id"].(string), "upl_") {
		t.Errorf("attribution = %v", r)
	}
}

func TestMQTTConnectNeedsAValidDeviceKey(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	keyID := keyIDOf(c.APIKey)

	if _, err := dialMQTT(t, keyID, keyID+".wrong", keyID); err == nil {
		t.Error("connected with a wrong secret")
	}
	other := connect(t, o, createVehicle(t, o, owner, "GR27", "gr27"), d, owner)
	if _, err := dialMQTT(t, keyIDOf(other.APIKey), c.APIKey, keyIDOf(other.APIKey)); err == nil {
		t.Error("connected with a username that is not the key's ID")
	}
	if _, err := dialMQTT(t, "ingest", "local-ingest-mqtt-password-guess", "ingest-"+newSlug()); err == nil {
		t.Error("connected as ingest with a guessed password")
	}

	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/disable", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	if _, err := dialMQTT(t, keyID, c.APIKey, keyID); err == nil {
		t.Error("connected with a disabled device's key")
	}
	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/enable", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	connectMQTT(t, c.APIKey)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	if _, err := dialMQTT(t, keyID, c.APIKey, keyID); err == nil {
		t.Error("connected with an archived vehicle's key")
	}
}

func TestMQTTClientIDMustStartWithTheKeyID(t *testing.T) {
	o, _, d, c, owner := connectedDevice(t)
	keyID := keyIDOf(c.APIKey)
	other := connect(t, o, createVehicle(t, o, owner, "GR27", "gr27"), d, owner)

	for _, clientID := range []string{"", "car", "ingest-" + newSlug(), keyIDOf(other.APIKey), keyID + "x", "x-" + keyID} {
		if _, err := dialMQTT(t, keyID, c.APIKey, clientID); err == nil {
			t.Errorf("connected with client ID %q", clientID)
		}
	}
	for _, clientID := range []string{keyID, keyID + "-car"} {
		if _, err := dialMQTT(t, keyID, c.APIKey, clientID); err != nil {
			t.Errorf("client ID %q refused: %v", clientID, err)
		}
	}
}

func TestMQTTClientsOnlyReachTheirOwnTopics(t *testing.T) {
	_, _, _, a, _ := connectedDevice(t)
	_, otherVehicle, _, b, _ := connectedDevice(t)
	client := connectMQTT(t, a.APIKey)

	resp, err := client.publishSignals(t, keyIDOf(b.APIKey), readings(1, "x"), "")
	if err == nil || resp == nil || resp.ReasonCode != 0x87 {
		t.Errorf("publish to another key's topic = %+v, %v", resp, err)
	}
	expectNoSignals(t, otherVehicle)
	for _, filter := range []string{"#", "ingest/+/signals", "ingest/" + keyIDOf(b.APIKey) + "/errors", "$share/ingest/ingest/+/signals"} {
		if code := client.subscribe(t, filter); code != 0x87 {
			t.Errorf("subscribe %s = %#x, want 0x87", filter, code)
		}
	}
	if code := client.subscribe(t, "ingest/"+keyIDOf(a.APIKey)+"/errors"); code >= 0x80 {
		t.Errorf("subscribe to own errors topic = %#x", code)
	}
}

func TestMQTTReportsRejectedSignals(t *testing.T) {
	_, v, _, c, _ := connectedDevice(t)
	keyID := keyIDOf(c.APIKey)
	client := connectMQTT(t, c.APIKey)
	client.subscribe(t, "ingest/"+keyID+"/errors")

	good := readings(2, "inverter.motor_temp")
	signals := []any{good[0], map[string]any{"name": "Not A Name", "ts": good[1].TS, "value": 1}, good[1]}
	if _, err := client.publishSignals(t, keyID, signals, "batch-7"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	report, p := client.nextReport(t)
	if report.Accepted != 2 || report.Rejected != 1 || len(report.Errors) != 1 || report.Errors[0].Index != 1 {
		t.Errorf("report = %+v", report)
	}
	if p.Properties == nil || string(p.Properties.CorrelationData) != "batch-7" {
		t.Errorf("report correlation data = %+v", p.Properties)
	}
	if n := storedSignals(t, v, 2); n != 2 || countUpload(t, report.UploadID) != 2 {
		t.Errorf("stored = %d", n)
	}

	if _, err := client.publishRaw(t, "ingest/"+keyID+"/signals", []byte(`{"signals": [`), ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if report, _ := client.nextReport(t); report.Message != "malformed JSON body" {
		t.Errorf("malformed report = %+v", report)
	}

	if _, err := client.publishSignals(t, keyID, readings(1, "inverter.rpm"), ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	client.expectNoReport(t, time.Second)
}

func TestMQTTRateLimits(t *testing.T) {
	o, v, _, c, _ := connectedDevice(t)
	keyID := keyIDOf(c.APIKey)
	setRateLimit(t, o, "ingest.mqtt.key.message_count", 1, 2)
	setRateLimit(t, o, "ingest.mqtt.org.signal_count", 1, 1000)
	client := connectMQTT(t, c.APIKey)
	client.subscribe(t, "ingest/"+keyID+"/errors")

	for i := range 3 {
		if _, err := client.publishSignals(t, keyID, readings(1, fmt.Sprintf("m%d", i)), ""); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}
	report, _ := client.nextReport(t)
	if !strings.Contains(report.Message, "too many messages") || report.RetryAfterMs <= 0 || report.Rejected != 1 {
		t.Errorf("message limit report = %+v", report)
	}
	if n := storedSignals(t, v, 2); n != 2 {
		t.Errorf("stored = %d, want 2", n)
	}

	postForm(t, "/admin/orgs/"+o.ID+"/rate-limits/ingest.mqtt.key.message_count/reset", nil).expect(t, http.StatusSeeOther)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	if _, err := client.publishSignals(t, keyID, readings(1001, "big"), ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if report, _ := client.nextReport(t); !strings.Contains(report.Message, "more signals than its rate limit") {
		t.Errorf("over-burst report = %+v", report)
	}
}

func TestMQTTDropsMessagesFromAReplacedKey(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	keyID := keyIDOf(c.APIKey)
	client := connectMQTT(t, c.APIKey)
	client.subscribe(t, "ingest/"+keyID+"/errors")

	var rotated connectedKey
	call(t, http.MethodPost, connectionPath(o, v, d)+"/key", nil, owner.Token).expect(t, http.StatusOK).decode(t, &rotated)
	time.Sleep(cacheTTL + 200*time.Millisecond)

	if _, err := client.publishSignals(t, keyID, readings(1, "x"), ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if report, _ := client.nextReport(t); report.Message == "" || report.Kind != "credential" {
		t.Errorf("report = %+v", report)
	}
	if _, err := dialMQTT(t, keyID, c.APIKey, keyID); err == nil {
		t.Error("connected with a replaced key")
	}
	expectNoSignals(t, v)

	connectMQTT(t, rotated.APIKey).publishSignals(t, keyIDOf(rotated.APIKey), readings(1, "x"), "")
	if n := storedSignals(t, v, 1); n != 1 {
		t.Errorf("stored = %d after publishing with the new key", n)
	}
}
