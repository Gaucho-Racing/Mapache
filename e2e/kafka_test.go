package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/oauth"
)

var kafkaAddr = envOr("E2E_KAFKA_ADDR", "localhost:19092")

// A new topic reaches ingest's consumer on its next metadata refresh and
// group rebalance, so the first records can take a few seconds to land.
const kafkaWait = 20 * time.Second

type kafkaTopics struct {
	SignalsTopic string
	FramesTopic  string
	ErrorsTopic  string
	GroupPrefix  string
}

type kafkaReport struct {
	mqttReport
	Partition int32 `json:"partition"`
	Offset    int64 `json:"offset"`
}

func kafkaPath(o org, v vehicle, d device) string { return connectionPath(o, v, d) + "/kafka" }

func topicsFor(keyID string) kafkaTopics {
	return kafkaTopics{SignalsTopic: "ingest." + keyID + ".signals", FramesTopic: "ingest." + keyID + ".frames", ErrorsTopic: "ingest." + keyID + ".errors", GroupPrefix: keyID}
}

// enableKafka turns Kafka on for the connection, which creates its key's topics.
func enableKafka(t *testing.T, o org, v vehicle, d device, u user) kafkaTopics {
	t.Helper()
	var c connection
	call(t, http.MethodPut, kafkaPath(o, v, d), nil, u.Token).expect(t, http.StatusOK).decode(t, &c)
	if c.KafkaEnabledAt == nil {
		t.Fatalf("kafka_enabled_at is unset after enabling: %+v", c)
	}
	return topicsFor(c.Key.ID)
}

// expectProduceRefused waits for the broker to stop accepting the key's
// records, which happens once its ACLs and topics are gone.
func expectProduceRefused(t *testing.T, cl *kgo.Client, topic string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := cl.ProduceSync(ctx, &kgo.Record{Topic: topic, Value: []byte(`{"signals": []}`)}).FirstErr()
	if err == nil {
		t.Errorf("produce to %s succeeded, want it refused", topic)
	}
}

func kafkaClient(t *testing.T, token string, opts ...kgo.Opt) *kgo.Client {
	t.Helper()
	cl, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(kafkaAddr),
		kgo.SASL(oauth.Auth{Token: token}.AsMechanism()),
		kgo.RequestRetries(1),
	}, opts...)...)
	if err != nil {
		t.Fatalf("kafka client: %v", err)
	}
	t.Cleanup(cl.Close)
	return cl
}

func produce(t *testing.T, cl *kgo.Client, topic string, value []byte, headers ...kgo.RecordHeader) (*kgo.Record, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := &kgo.Record{Topic: topic, Value: value, Headers: headers}
	return r, cl.ProduceSync(ctx, r).FirstErr()
}

func produceSignals(t *testing.T, cl *kgo.Client, topic string, signals any, headers ...kgo.RecordHeader) *kgo.Record {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"signals": signals})
	if err != nil {
		t.Fatal(err)
	}
	r, err := produce(t, cl, topic, payload, headers...)
	if err != nil {
		t.Fatalf("produce to %s: %v", topic, err)
	}
	return r
}

func reportReader(t *testing.T, token string, topics kafkaTopics) *kgo.Client {
	t.Helper()
	return kafkaClient(t, token,
		kgo.ConsumerGroup(topics.GroupPrefix+"-"+newSlug()),
		kgo.ConsumeTopics(topics.ErrorsTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
}

func nextKafkaReport(t *testing.T, cl *kgo.Client) (kafkaReport, *kgo.Record) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), kafkaWait)
	defer cancel()
	for {
		fetches := cl.PollRecords(ctx, 1)
		if err := ctx.Err(); err != nil {
			t.Fatal("no report on the errors topic")
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			t.Fatalf("read errors topic: %v", errs[0].Err)
		}
		if records := fetches.Records(); len(records) > 0 {
			var rep kafkaReport
			if err := json.Unmarshal(records[0].Value, &rep); err != nil {
				t.Fatalf("decode report %s: %v", records[0].Value, err)
			}
			return rep, records[0]
		}
	}
}

func TestKafkaProduceStoresAttributedSignals(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	topics := enableKafka(t, o, v, d, owner)
	if want := topicsFor(keyIDOf(c.APIKey)); topics != want {
		t.Fatalf("topics = %+v, want %+v", topics, want)
	}
	if again := enableKafka(t, o, v, d, owner); again != topics {
		t.Errorf("enabling again = %+v", again)
	}
	token := deviceToken(t, c.APIKey)

	produceSignals(t, kafkaClient(t, token), topics.SignalsTopic, readings(3, "inverter.motor_temp"))
	if n := storedSignalsWithin(t, v, 3, kafkaWait); n != 3 {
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

func TestKafkaToggleNeedsDevicesManage(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	member := join(t, o, owner)
	call(t, http.MethodPut, kafkaPath(o, v, d), nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPut, kafkaPath(o, v, d), nil, c.APIKey).expect(t, http.StatusUnauthorized)
	call(t, http.MethodPut, kafkaPath(o, v, d), nil, deviceToken(t, c.APIKey)).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, "/api/ingest/kafka/provision", nil, c.APIKey).expect(t, http.StatusNotFound)

	enableKafka(t, o, v, d, owner)
	call(t, http.MethodDelete, kafkaPath(o, v, d), nil, member.Token).expect(t, http.StatusForbidden)
}

func TestKafkaDisableCutsOffTheKey(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	topics := enableKafka(t, o, v, d, owner)
	cl := kafkaClient(t, deviceToken(t, c.APIKey))
	produceSignals(t, cl, topics.SignalsTopic, readings(1, "before"))
	if n := storedSignalsWithin(t, v, 1, kafkaWait); n != 1 {
		t.Fatalf("stored = %d while enabled", n)
	}

	var off connection
	call(t, http.MethodDelete, kafkaPath(o, v, d), nil, owner.Token).expect(t, http.StatusOK).decode(t, &off)
	if off.KafkaEnabledAt != nil {
		t.Errorf("kafka_enabled_at = %v after disabling", off.KafkaEnabledAt)
	}
	expectProduceRefused(t, cl, topics.SignalsTopic)
	call(t, http.MethodDelete, kafkaPath(o, v, d), nil, owner.Token).expect(t, http.StatusOK)

	if again := enableKafka(t, o, v, d, owner); again != topics {
		t.Errorf("re-enabled topics = %+v", again)
	}
	produceSignals(t, kafkaClient(t, deviceToken(t, c.APIKey)), topics.SignalsTopic, readings(1, "again"))
	if n := storedSignalsWithin(t, v, 2, kafkaWait); n != 2 {
		t.Errorf("stored = %d after enabling again, want 2", n)
	}
}

func TestKafkaFollowsTheConnection(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	topics := enableKafka(t, o, v, d, owner)
	cl := kafkaClient(t, deviceToken(t, c.APIKey))

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPut, kafkaPath(o, v, d), nil, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/unarchive", nil, owner.Token).expect(t, http.StatusOK)

	call(t, http.MethodDelete, connectionPath(o, v, d), nil, owner.Token).expect(t, http.StatusNoContent)
	expectProduceRefused(t, cl, topics.SignalsTopic)
}

func TestKafkaConnectNeedsAValidDeviceToken(t *testing.T) {
	_, _, _, c, owner := connectedDevice(t)
	token := deviceToken(t, c.APIKey)
	for name, bad := range map[string]string{
		"tampered":   token[:len(token)-4] + "AAAA",
		"user token": owner.Token,
		"raw key":    c.APIKey,
	} {
		cl := kafkaClient(t, bad)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := cl.Ping(ctx)
		cancel()
		if err == nil {
			t.Errorf("connected with a %s", name)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := kafkaClient(t, token).Ping(ctx); err != nil {
		t.Errorf("valid device token refused: %v", err)
	}
}

func TestKafkaKeysOnlyReachTheirOwnTopics(t *testing.T) {
	o1, v1, d1, a, owner1 := connectedDevice(t)
	o2, otherVehicle, d2, b, owner2 := connectedDevice(t)
	mine := enableKafka(t, o1, v1, d1, owner1)
	theirs := enableKafka(t, o2, otherVehicle, d2, owner2)
	token := deviceToken(t, a.APIKey)
	cl := kafkaClient(t, token)

	_, err := produce(t, cl, theirs.SignalsTopic, []byte(`{"signals": []}`))
	if !errors.Is(err, kerr.TopicAuthorizationFailed) {
		t.Errorf("produce to another key's topic = %v", err)
	}
	if _, err := produce(t, cl, mine.ErrorsTopic, []byte(`{}`)); !errors.Is(err, kerr.TopicAuthorizationFailed) {
		t.Errorf("produce to own errors topic = %v", err)
	}
	expectNoSignals(t, otherVehicle)

	reader := kafkaClient(t, token,
		kgo.ConsumerGroup(mine.GroupPrefix+"-"+newSlug()),
		kgo.ConsumeTopics(theirs.ErrorsTopic),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if errs := reader.PollFetches(ctx).Errors(); len(errs) == 0 || !errors.Is(errs[0].Err, kerr.TopicAuthorizationFailed) {
		t.Errorf("read another key's errors topic = %v", errs)
	}

	foreignGroup := kafkaClient(t, token,
		kgo.ConsumerGroup(keyIDOf(b.APIKey)+"-"+newSlug()),
		kgo.ConsumeTopics(mine.ErrorsTopic),
	)
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if errs := foreignGroup.PollFetches(ctx).Errors(); len(errs) == 0 || !errors.Is(errs[0].Err, kerr.GroupAuthorizationFailed) {
		t.Errorf("join another key's consumer group = %v", errs)
	}
}

func TestKafkaReportsRejectedSignals(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	topics := enableKafka(t, o, v, d, owner)
	token := deviceToken(t, c.APIKey)
	cl := kafkaClient(t, token)
	reports := reportReader(t, token, topics)

	good := readings(2, "inverter.motor_temp")
	signals := []any{good[0], map[string]any{"name": "Not A Name", "ts": good[1].TS, "value": 1}, good[1]}
	sent := produceSignals(t, cl, topics.SignalsTopic, signals, kgo.RecordHeader{Key: "batch", Value: []byte("7")})
	report, r := nextKafkaReport(t, reports)
	if report.Accepted != 2 || report.Rejected != 1 || len(report.Errors) != 1 || report.Errors[0].Index != 1 {
		t.Errorf("report = %+v", report)
	}
	if report.Partition != sent.Partition || report.Offset != sent.Offset {
		t.Errorf("report is about %d/%d, sent %d/%d", report.Partition, report.Offset, sent.Partition, sent.Offset)
	}
	if len(r.Headers) != 1 || r.Headers[0].Key != "batch" || string(r.Headers[0].Value) != "7" {
		t.Errorf("report headers = %+v", r.Headers)
	}
	if n := storedSignalsWithin(t, v, 2, kafkaWait); n != 2 || countUpload(t, report.UploadID) != 2 {
		t.Errorf("stored = %d", n)
	}

	if _, err := produce(t, cl, topics.SignalsTopic, []byte(`{"signals": [`)); err != nil {
		t.Fatalf("produce: %v", err)
	}
	if report, _ := nextKafkaReport(t, reports); report.Message != "malformed JSON body" {
		t.Errorf("malformed report = %+v", report)
	}
}

func TestKafkaRateLimits(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	setRateLimit(t, o, "ingest.kafka.key.message_count", 1, 2)
	setRateLimit(t, o, "ingest.kafka.org.signal_count", 1, 1000)
	topics := enableKafka(t, o, v, d, owner)
	token := deviceToken(t, c.APIKey)
	cl := kafkaClient(t, token)
	reports := reportReader(t, token, topics)

	for i := range 3 {
		produceSignals(t, cl, topics.SignalsTopic, readings(1, fmt.Sprintf("m%d", i)))
	}
	report, _ := nextKafkaReport(t, reports)
	if !strings.Contains(report.Message, "too many messages") || report.RetryAfterMs <= 0 || report.Rejected != 1 {
		t.Errorf("message limit report = %+v", report)
	}
	if n := storedSignalsWithin(t, v, 2, kafkaWait); n != 2 {
		t.Errorf("stored = %d, want 2", n)
	}

	postForm(t, "/admin/orgs/"+o.ID+"/rate-limits/ingest.kafka.key.message_count/reset", nil).expect(t, http.StatusSeeOther)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	produceSignals(t, cl, topics.SignalsTopic, readings(1001, "big"))
	if report, _ := nextKafkaReport(t, reports); !strings.Contains(report.Message, "more signals than its rate limit") {
		t.Errorf("over-burst report = %+v", report)
	}
}

// Replacing a key moves Kafka to the new key's topics and deletes the old
// key's, so its still-valid access token is cut off at once.
func TestKafkaMovesToAReplacedKey(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	old := enableKafka(t, o, v, d, owner)
	cl := kafkaClient(t, deviceToken(t, c.APIKey))
	produceSignals(t, cl, old.SignalsTopic, readings(1, "before"))
	if n := storedSignalsWithin(t, v, 1, kafkaWait); n != 1 {
		t.Fatalf("stored = %d before replacing the key", n)
	}

	var rotated connectedKey
	call(t, http.MethodPost, connectionPath(o, v, d)+"/key", nil, owner.Token).expect(t, http.StatusOK).decode(t, &rotated)
	if rotated.Connection.KafkaEnabledAt == nil {
		t.Fatalf("kafka is off after replacing the key: %+v", rotated.Connection)
	}
	expectProduceRefused(t, cl, old.SignalsTopic)

	fresh := topicsFor(keyIDOf(rotated.APIKey))
	produceSignals(t, kafkaClient(t, deviceToken(t, rotated.APIKey)), fresh.SignalsTopic, readings(1, "after"))
	if n := storedSignalsWithin(t, v, 2, kafkaWait); n != 2 {
		t.Errorf("stored = %d with the new key, want 2", n)
	}
}
