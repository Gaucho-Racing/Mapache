package mqtt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/service"
)

type received struct {
	pub    *paho.Publish
	client *paho.Client
	conn   uint64
}

type pending struct {
	received
	part *service.Part
}

// Report is published to a key's errors topic when a message is refused in
// whole or in part. It mirrors the HTTP upload response.
type Report struct {
	Message      string             `json:"message,omitempty"`
	RetryAfterMs int64              `json:"retry_after_ms,omitempty"`
	UploadID     string             `json:"upload_id,omitempty"`
	Accepted     int                `json:"accepted"`
	Rejected     int                `json:"rejected"`
	Errors       []service.RowError `json:"errors"`
}

// Consumer reads every device's signals topic through a shared subscription,
// so each message goes to exactly one ingest replica. A message is acked only
// once its signals are in ClickHouse; until then EMQX holds it, and gives it
// to another replica if this one's session expires.
type Consumer struct {
	resolver *service.Resolver
	limiter  *service.Limiter
	cm       *autopaho.ConnectionManager
	msgs     chan received
	// conn counts lost connections. Acking a message from an earlier
	// connection could ack an unrelated packet with the same ID on the new
	// one, so those are left for EMQX to redeliver.
	conn    atomic.Uint64
	pending []pending
	signals int

	stop    context.CancelFunc
	stopped chan struct{}
}

func Start(resolver *service.Resolver, limiter *service.Limiter) (*Consumer, error) {
	server, err := url.Parse(config.MQTTURL)
	if err != nil {
		return nil, fmt.Errorf("parse INGEST_MQTT_URL: %w", err)
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("hostname for mqtt client id: %w", err)
	}
	c := &Consumer{
		resolver: resolver,
		limiter:  limiter,
		msgs:     make(chan received, config.MQTTReceiveMaximum),
		stopped:  make(chan struct{}),
	}
	receiveMaximum := uint16(config.MQTTReceiveMaximum)
	cfg := autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{server},
		KeepAlive:                     20,
		CleanStartOnInitialConnection: false,
		SessionExpiryInterval:         config.MQTTSessionExpiry,
		ReconnectBackoff:              func(int) time.Duration { return 2 * time.Second },
		ConnectUsername:               config.MQTTUsername,
		ConnectPassword:               []byte(config.MQTTPassword),
		ConnectPacketBuilder: func(p *paho.Connect, _ *url.URL) (*paho.Connect, error) {
			if p.Properties == nil {
				p.Properties = &paho.ConnectProperties{}
			}
			p.Properties.ReceiveMaximum = &receiveMaximum
			return p, nil
		},
		OnConnectionUp: func(cm *autopaho.ConnectionManager, _ *paho.Connack) {
			slog.Info("connected to mqtt", "url", server.Redacted())
			go c.subscribe(cm)
		},
		OnConnectionDown: func() bool {
			c.conn.Add(1)
			slog.Warn("lost mqtt connection, reconnecting")
			return true
		},
		OnConnectError: func(err error) { slog.Error("connect to mqtt", "error", err) },
		ClientConfig: paho.ClientConfig{
			ClientID:                   config.MQTTClientIDPrefix + host,
			EnableManualAcknowledgment: true,
			OnPublishReceived: []func(paho.PublishReceived) (bool, error){func(pr paho.PublishReceived) (bool, error) {
				c.msgs <- received{pub: pr.Packet, client: pr.Client, conn: c.conn.Load()}
				return true, nil
			}},
			OnClientError: func(err error) { slog.Error("mqtt client", "error", err) },
		},
	}
	c.cm, err = autopaho.NewConnection(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("start mqtt connection: %w", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	c.stop = stop
	go c.run(ctx)
	return c, nil
}

func (c *Consumer) subscribe(cm *autopaho.ConnectionManager) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	filter := "$share/" + config.MQTTShareGroup + "/" + service.SignalsTopic("+")
	if _, err := cm.Subscribe(ctx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: filter, QoS: 1}}}); err != nil {
		slog.Error("subscribe to mqtt signals", "filter", filter, "error", err)
	}
}

// Shutdown stops taking messages, stores and acks what it already has, and
// disconnects. Messages still queued are redelivered by EMQX.
func (c *Consumer) Shutdown(ctx context.Context) {
	c.stop()
	select {
	case <-c.stopped:
	case <-ctx.Done():
	}
	// paho sends manual acks on a 50ms ticker; give it a few before disconnecting.
	time.Sleep(200 * time.Millisecond)
	if err := c.cm.Disconnect(ctx); err != nil {
		slog.Warn("disconnect from mqtt", "error", err)
	}
}

func (c *Consumer) run(ctx context.Context) {
	defer close(c.stopped)
	ticker := time.NewTicker(config.MQTTFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			c.flush(final)
			cancel()
			return
		case m := <-c.msgs:
			c.handle(ctx, m)
			if c.signals >= config.MQTTFlushSignals || len(c.pending) >= config.MQTTFlushMessages {
				c.flush(ctx)
			}
		case <-ticker.C:
			c.flush(ctx)
		}
	}
}

// handle validates one message and queues it. Every message is queued, even
// one that stores nothing, because acks must go out in the order messages
// arrived.
func (c *Consumer) handle(ctx context.Context, m received) {
	item := pending{received: m}
	defer func() { c.pending = append(c.pending, item) }()

	keyID, ok := service.KeyIDFromSignalsTopic(m.pub.Topic)
	if !ok {
		slog.Warn("dropping mqtt message on unexpected topic", "topic", m.pub.Topic)
		return
	}
	up, err := c.resolve(ctx, keyID)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			c.report(ctx, keyID, m.pub, &Report{Message: err.Error(), Errors: []service.RowError{}})
		}
		return
	}

	batch, result, err := service.Decode(bytes.NewReader(m.pub.Payload), config.MQTTMaxSignals, time.Now())
	if err != nil {
		c.report(ctx, keyID, m.pub, &Report{Message: decodeMessage(err), Errors: []service.RowError{}})
		return
	}
	if err := c.limiter.TakeMessage(ctx, up, batch.Len()); err != nil {
		rep := &Report{Message: err.Error(), Rejected: batch.Len() + result.Rejected, Errors: []service.RowError{}}
		var limit *service.LimitError
		if errors.As(err, &limit) {
			rep.RetryAfterMs = limit.RetryAfter.Milliseconds()
		}
		c.report(ctx, keyID, m.pub, rep)
		return
	}

	uploadID := service.NewUploadID()
	if batch.Len() > 0 {
		item.part = &service.Part{Uploader: up, UploadID: uploadID, Batch: batch}
		c.signals += batch.Len()
	}
	if result.Rejected > 0 {
		c.report(ctx, keyID, m.pub, &Report{UploadID: uploadID, Accepted: result.Accepted, Rejected: result.Rejected, Errors: result.Errors})
	}
}

// resolve waits out core or auth being unavailable rather than dropping the
// message: holding it back makes EMQX queue the rest behind it.
func (c *Consumer) resolve(ctx context.Context, keyID string) (*service.Uploader, error) {
	for attempt := 0; ; attempt++ {
		up, err := c.resolver.ResolveKeyID(ctx, keyID)
		if !errors.Is(err, service.ErrUnavailable) {
			return up, err
		}
		slog.Error("resolve mqtt key, retrying", "key_id", keyID, "error", err)
		if err := sleep(ctx, backoff(attempt)); err != nil {
			return nil, err
		}
	}
}

func (c *Consumer) flush(ctx context.Context) {
	if len(c.pending) == 0 {
		return
	}
	var parts []service.Part
	for _, p := range c.pending {
		if p.part != nil {
			parts = append(parts, *p.part)
		}
	}
	for attempt := 0; len(parts) > 0; attempt++ {
		err := service.InsertParts(ctx, database.CH, parts, config.InsertBlockSize)
		if err == nil {
			break
		}
		slog.Error("insert mqtt signals, retrying", "messages", len(c.pending), "signals", c.signals, "error", err)
		if sleep(ctx, backoff(attempt)) != nil {
			return
		}
	}
	current := c.conn.Load()
	for _, p := range c.pending {
		if p.conn != current {
			continue
		}
		if err := p.client.Ack(p.pub); err != nil {
			slog.Warn("ack mqtt message", "error", err)
		}
	}
	c.pending, c.signals = c.pending[:0], 0
}

func (c *Consumer) report(ctx context.Context, keyID string, pub *paho.Publish, rep *Report) {
	payload, err := json.Marshal(rep)
	if err != nil {
		slog.Error("encode mqtt report", "error", err)
		return
	}
	out := &paho.Publish{
		Topic:      service.ErrorsTopic(keyID),
		QoS:        0,
		Payload:    payload,
		Properties: &paho.PublishProperties{ContentType: "application/json"},
	}
	if pub.Properties != nil {
		out.Properties.CorrelationData = pub.Properties.CorrelationData
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := c.cm.Publish(ctx, out); err != nil {
		slog.Warn("publish mqtt report", "key_id", keyID, "error", err)
	}
}

func decodeMessage(err error) string {
	var bad *service.BadRequestError
	switch {
	case errors.As(err, &bad):
		return bad.Message
	case errors.Is(err, service.ErrTooManySignals):
		return "a message holds at most " + strconv.Itoa(config.MQTTMaxSignals) + " signals; split it into smaller messages"
	}
	return "could not read the message; it must be a JSON object"
}

func backoff(attempt int) time.Duration {
	return min(time.Duration(1<<min(attempt, 4))*time.Second, 10*time.Second)
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
