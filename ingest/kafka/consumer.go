package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/plain"
)

var limits = service.MessageLimits{
	Messages:   ratelimit.IngestKafkaKeyMessageCount,
	KeySignals: ratelimit.IngestKafkaKeySignalCount,
	OrgSignals: ratelimit.IngestKafkaOrgSignalCount,
}

var ingestTopicPattern = regexp.MustCompile(`^ingest\.(mpk_[0-9a-z]{26})\.(signals|frames)$`)

var keyIDPattern = regexp.MustCompile(`^mpk_[0-9a-z]{26}$`)

func ValidKeyID(keyID string) bool { return keyIDPattern.MatchString(keyID) }

func SignalsTopic(keyID string) string { return "ingest." + keyID + ".signals" }

func FramesTopic(keyID string) string { return "ingest." + keyID + ".frames" }

func ErrorsTopic(keyID string) string { return "ingest." + keyID + ".errors" }

func keyIDFromTopic(topic string) (keyID, kind string, ok bool) {
	m := ingestTopicPattern.FindStringSubmatch(topic)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// Report is produced to a key's errors topic. Partition and offset identify
// the record it is about.
type Report struct {
	service.Report
	Partition int32 `json:"partition"`
	Offset    int64 `json:"offset"`
}

// Consumer reads every provisioned key's signals topic in one consumer group,
// so each partition goes to exactly one ingest replica. Offsets are committed
// only once a batch is in ClickHouse; until then a rebalance or restart
// replays it, which is safe because the signal table replaces equal rows.
type Consumer struct {
	resolver *service.Resolver
	limiter  *service.Limiter
	recorder *service.Recorder
	schemas  *service.CANSchemas
	cl       *kgo.Client
	adm      *kadm.Client

	parts   []service.Part
	events  []service.Event
	records int
	signals int
	// aborted is set when shutdown interrupts a record before it was handled,
	// so the batch holding it must not be committed.
	aborted bool

	stop    context.CancelFunc
	stopped chan struct{}
}

func Start(resolver *service.Resolver, limiter *service.Limiter, recorder *service.Recorder, schemas *service.CANSchemas) (*Consumer, error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("hostname for kafka client id: %w", err)
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(config.KafkaBrokers, ",")...),
		kgo.SASL(plain.Auth{User: config.KafkaUsername, Pass: config.KafkaPassword}.AsMechanism()),
		kgo.ClientID("ingest-"+host),
		kgo.ConsumerGroup(config.KafkaGroup),
		kgo.ConsumeRegex(),
		kgo.ConsumeTopics(ingestTopicPattern.String()),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.MetadataMaxAge(config.KafkaMetadataMaxAge),
	)
	if err != nil {
		return nil, fmt.Errorf("start kafka client: %w", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	c := &Consumer{
		resolver: resolver,
		limiter:  limiter,
		recorder: recorder,
		schemas:  schemas,
		cl:       cl,
		adm:      kadm.NewClient(cl),
		stop:     stop,
		stopped:  make(chan struct{}),
	}
	go c.run(ctx)
	return c, nil
}

// Provision creates a key's topics and the ACLs that let only that key
// produce signals and read its own reports. It is idempotent. Segments roll
// at the retention period so short retentions actually apply.
func (c *Consumer) Provision(ctx context.Context, keyID string) error {
	topics := map[string]time.Duration{
		SignalsTopic(keyID): config.KafkaSignalsRetention,
		FramesTopic(keyID):  config.KafkaSignalsRetention,
		ErrorsTopic(keyID):  config.KafkaErrorsRetention,
	}
	for topic, retention := range topics {
		ms := strconv.FormatInt(retention.Milliseconds(), 10)
		configs := map[string]*string{"retention.ms": &ms, "segment.ms": &ms}
		if _, err := c.adm.CreateTopic(ctx, 1, -1, configs, topic); err != nil && !errors.Is(err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("create topic %s: %w", topic, err)
		}
	}
	principal := "User:" + keyID
	acls := []*kadm.ACLBuilder{
		kadm.NewACLs().Allow(principal).Topics(SignalsTopic(keyID), FramesTopic(keyID)).Operations(kadm.OpWrite, kadm.OpDescribe),
		kadm.NewACLs().Allow(principal).Topics(ErrorsTopic(keyID)).Operations(kadm.OpRead, kadm.OpDescribe),
		kadm.NewACLs().Allow(principal).Groups(keyID).ResourcePatternType(kadm.ACLPatternPrefixed).Operations(kadm.OpRead, kadm.OpDescribe),
	}
	for _, b := range acls {
		results, err := c.adm.CreateACLs(ctx, b)
		if err != nil {
			return fmt.Errorf("create acls: %w", err)
		}
		for _, r := range results {
			if r.Err != nil {
				return fmt.Errorf("create acl on %s: %w", r.Name, r.Err)
			}
		}
	}
	c.cl.ForceMetadataRefresh()
	return nil
}

// RevokeAccess deletes a key's ACLs, so its clients are cut off at once. Its
// topics stay, so ingest still consumes what was already produced and the key
// can be given access again without recreating them. It is idempotent.
func (c *Consumer) RevokeAccess(ctx context.Context, keyID string) error {
	filter := kadm.NewACLs().Allow("User:" + keyID).AllowHosts().
		AnyResource().ResourcePatternType(kadm.ACLPatternAny).Operations()
	results, err := c.adm.DeleteACLs(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete acls: %w", err)
	}
	for _, r := range results {
		if r.Err != nil {
			return fmt.Errorf("delete acls of %s: %w", keyID, r.Err)
		}
	}
	return nil
}

// Deprovision revokes a retired key's access and deletes its topics. Retired
// keys never come back, so their topic names are never reused, which would
// leave consumers fetching the old topic's ID. It is idempotent.
func (c *Consumer) Deprovision(ctx context.Context, keyID string) error {
	if err := c.RevokeAccess(ctx, keyID); err != nil {
		return err
	}
	deleted, err := c.adm.DeleteTopics(ctx, SignalsTopic(keyID), FramesTopic(keyID), ErrorsTopic(keyID))
	if err != nil {
		return fmt.Errorf("delete topics: %w", err)
	}
	for topic, r := range deleted {
		if r.Err != nil && !errors.Is(r.Err, kerr.UnknownTopicOrPartition) {
			return fmt.Errorf("delete topic %s: %w", topic, r.Err)
		}
	}
	c.cl.ForceMetadataRefresh()
	return nil
}

// Shutdown stops polling, stores and commits what it already has, and leaves
// the group so its partitions move to another replica straight away.
func (c *Consumer) Shutdown(ctx context.Context) {
	c.stop()
	select {
	case <-c.stopped:
	case <-ctx.Done():
	}
	c.cl.Close()
}

func (c *Consumer) run(ctx context.Context) {
	defer close(c.stopped)
	for ctx.Err() == nil {
		c.poll(ctx, ctx)
		deadline, cancel := context.WithTimeout(ctx, config.KafkaFlushInterval)
		for deadline.Err() == nil && c.signals < config.KafkaFlushSignals && c.records < config.KafkaFlushRecords {
			c.poll(ctx, deadline)
		}
		cancel()
		if ctx.Err() != nil {
			break
		}
		c.flush(ctx)
		c.cl.AllowRebalance()
	}
	final, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !c.aborted {
		c.flush(final)
	}
	c.cl.AllowRebalance()
}

func (c *Consumer) poll(ctx, wait context.Context) {
	fetches := c.cl.PollRecords(wait, config.KafkaFlushRecords-c.records)
	fetches.EachError(func(topic string, partition int32, err error) {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			slog.Error("kafka fetch", "topic", topic, "partition", partition, "error", err)
		}
	})
	fetches.EachRecord(func(r *kgo.Record) { c.handle(ctx, r) })
}

func (c *Consumer) handle(ctx context.Context, r *kgo.Record) {
	if c.aborted {
		return
	}
	c.records++
	keyID, kind, ok := keyIDFromTopic(r.Topic)
	if !ok {
		slog.Warn("dropping kafka record on unexpected topic", "topic", r.Topic)
		return
	}
	up, err := service.ResolveKeyIDWaiting(ctx, c.resolver, keyID)
	if err != nil {
		if ctx.Err() != nil {
			c.aborted = true
			return
		}
		rep := &service.Report{Message: err.Error(), Errors: []service.RowError{}, Kind: service.ProblemCredential}
		c.events = append(c.events, service.MessageEvent(up, service.TransportKafka, r.Value, nil, rep))
		c.report(keyID, r, rep)
		return
	}
	var part *service.Part
	var rep *service.Report
	if kind == "frames" {
		timeline, err := service.TimelineWaiting(ctx, c.schemas, up)
		if err != nil {
			c.aborted = true
			return
		}
		part, rep = c.limiter.FrameMessage(ctx, up, r.Value, config.KafkaMaxSignals, limits, timeline)
	} else {
		part, rep = c.limiter.Message(ctx, up, r.Value, config.KafkaMaxSignals, limits)
	}
	c.events = append(c.events, service.MessageEvent(up, service.TransportKafka, r.Value, part, rep))
	if part != nil {
		c.parts = append(c.parts, *part)
		c.signals += part.Batch.Len()
		service.PublishLive(*part)
	}
	if rep != nil {
		c.report(keyID, r, rep)
	}
}

func (c *Consumer) flush(ctx context.Context) {
	if c.records == 0 {
		return
	}
	for attempt := 0; len(c.parts) > 0; attempt++ {
		err := service.InsertParts(ctx, database.CH, c.parts, config.InsertBlockSize)
		if err == nil {
			break
		}
		slog.Error("insert kafka signals, retrying", "records", c.records, "signals", c.signals, "error", err)
		if service.Sleep(ctx, service.Backoff(attempt)) != nil {
			return
		}
	}
	if err := c.cl.CommitUncommittedOffsets(ctx); err != nil {
		slog.Warn("commit kafka offsets", "error", err)
	}
	for _, ev := range c.events {
		c.recorder.Record(ev)
	}
	c.parts, c.events, c.records, c.signals = c.parts[:0], c.events[:0], 0, 0
}

func (c *Consumer) report(keyID string, r *kgo.Record, rep *service.Report) {
	payload, err := json.Marshal(Report{Report: *rep, Partition: r.Partition, Offset: r.Offset})
	if err != nil {
		slog.Error("encode kafka report", "error", err)
		return
	}
	out := &kgo.Record{Topic: ErrorsTopic(keyID), Key: r.Key, Value: payload, Headers: r.Headers}
	c.cl.Produce(context.Background(), out, func(_ *kgo.Record, err error) {
		if err != nil {
			slog.Warn("produce kafka report", "key_id", keyID, "error", err)
		}
	})
}
