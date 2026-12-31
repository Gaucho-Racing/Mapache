package mqtt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"sync/atomic"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
)

type received struct {
	pub    *paho.Publish
	client *paho.Client
	conn   uint64
}

var limits = service.MessageLimits{
	Messages:   ratelimit.IngestMQTTKeyMessageCount,
	KeySignals: ratelimit.IngestMQTTKeySignalCount,
	OrgSignals: ratelimit.IngestMQTTOrgSignalCount,
}

type pending struct {
	received
	part  *service.Part
	event service.Event
}

// Consumer reads every device's signals topic through a shared subscription,
// so each message goes to exactly one ingest replica. A message is acked only
// once its signals are in ClickHouse; until then EMQX holds it, and gives it
// to another replica if this one's session expires.
type Consumer struct {
	resolver *service.Resolver
	limiter  *service.Limiter
	recorder *service.Recorder
	schemas  *service.CANSchemas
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

func Start(resolver *service.Resolver, limiter *service.Limiter, recorder *service.Recorder, schemas *service.CANSchemas) (*Consumer, error) {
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
		recorder: recorder,
		schemas:  schemas,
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
		// Ending the session on a clean shutdown makes EMQX hand its unacked
		// messages to another replica now rather than when the session expires,
		// and stops it routing new ones to a replica that is gone.
		DisconnectPacketBuilder: func() *paho.Disconnect {
			expiry := uint32(0)
			return &paho.Disconnect{ReasonCode: 0, Properties: &paho.DisconnectProperties{SessionExpiryInterval: &expiry}}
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
	share := "$share/" + config.MQTTShareGroup + "/"
	subs := []paho.SubscribeOptions{
		{Topic: share + service.SignalsTopic("+"), QoS: 1},
		{Topic: share + service.FramesTopic("+"), QoS: 1},
	}
	if _, err := cm.Subscribe(ctx, &paho.Subscribe{Subscriptions: subs}); err != nil {
		slog.Error("subscribe to mqtt ingest topics", "error", err)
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

	keyID, kind, ok := service.KeyIDFromTopic(m.pub.Topic)
	if !ok {
		slog.Warn("dropping mqtt message on unexpected topic", "topic", m.pub.Topic)
		return
	}
	up, err := service.ResolveKeyIDWaiting(ctx, c.resolver, keyID)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			rep := &service.Report{Message: err.Error(), Errors: []service.RowError{}, Kind: service.ProblemCredential}
			item.event = service.MessageEvent(up, service.TransportMQTT, m.pub.Payload, nil, rep)
			c.report(ctx, keyID, m.pub, rep)
		}
		return
	}
	var part *service.Part
	var rep *service.Report
	if kind == "frames" {
		timeline, err := service.TimelineWaiting(ctx, c.schemas, up)
		if err != nil {
			return
		}
		part, rep = c.limiter.FrameMessage(ctx, up, m.pub.Payload, config.MQTTMaxSignals, limits, timeline)
	} else {
		part, rep = c.limiter.Message(ctx, up, m.pub.Payload, config.MQTTMaxSignals, limits)
	}
	item.event = service.MessageEvent(up, service.TransportMQTT, m.pub.Payload, part, rep)
	if part != nil {
		item.part = part
		c.signals += part.Batch.Len()
		service.PublishLive(*part)
	}
	if rep != nil {
		c.report(ctx, keyID, m.pub, rep)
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
		if service.Sleep(ctx, service.Backoff(attempt)) != nil {
			return
		}
	}
	current := c.conn.Load()
	for _, p := range c.pending {
		c.recorder.Record(p.event)
		if p.conn != current {
			continue
		}
		if err := p.client.Ack(p.pub); err != nil {
			slog.Warn("ack mqtt message", "error", err)
		}
	}
	c.pending, c.signals = c.pending[:0], 0
}

func (c *Consumer) report(ctx context.Context, keyID string, pub *paho.Publish, rep *service.Report) {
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
