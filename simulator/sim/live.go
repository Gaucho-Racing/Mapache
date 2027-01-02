package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/eclipse/paho.golang/paho"
)

func stream(ctx context.Context, broker, key string, o Options) error {
	return streamAt(ctx, broker, key, o, nil)
}

// Record the actual first sample timestamp for bounded read-back queries.
func streamAt(ctx context.Context, broker, key string, o Options, first *time.Time) error {
	id, secret, ok := strings.Cut(key, ".")
	if !ok || secret == "" || !strings.HasPrefix(id, "mpk_") {
		return fmt.Errorf("invalid simulator key")
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", broker)
	if err != nil {
		return err
	}
	defer conn.Close()

	// A QoS 1 PUBACK acknowledges the broker, not the ClickHouse write.
	// Mapache reports rejected readings separately on the device error topic.
	reports := make(chan error, 1)
	c := paho.NewClient(paho.ClientConfig{
		Conn: conn,
		OnPublishReceived: []func(paho.PublishReceived) (bool, error){func(p paho.PublishReceived) (bool, error) {
			var r struct {
				Message, Kind string
				Rejected      int
			}
			if err := json.Unmarshal(p.Packet.Payload, &r); err != nil {
				return false, err
			}
			select {
			case reports <- fmt.Errorf("ingest %s: %s (%d rejected)", r.Kind, r.Message, r.Rejected):
			default:
			}
			return true, nil
		}},
	})
	_, err = c.Connect(ctx, &paho.Connect{
		ClientID: id + "-simulator", Username: id, UsernameFlag: true,
		Password: []byte(key), PasswordFlag: true, KeepAlive: 30, CleanStart: true,
	})
	if err != nil {
		return fmt.Errorf("MQTT connect: %w", err)
	}
	defer c.Disconnect(&paho.Disconnect{})
	prefix := "ingest/" + id + "/"
	sub, err := c.Subscribe(ctx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: prefix + "errors", QoS: 1}}})
	if err != nil {
		return fmt.Errorf("MQTT subscribe: %w", err)
	}
	if len(sub.Reasons) != 1 || sub.Reasons[0] >= 128 {
		return fmt.Errorf("MQTT error subscription denied")
	}

	if o.progress == nil {
		fmt.Printf("Streaming GR26 Simulator (%s) over MQTT at %d Hz. Press Ctrl+C to stop.\n", o.Scenario, o.Hz)
	}
	start := time.Now()
	if first != nil {
		*first = time.UnixMicro(start.UnixMicro()).UTC()
	}
	d := o.drive(start)
	count := 0
	if o.progress == nil {
		defer func() { fmt.Printf("Published %d samples to the broker.\n", count) }()
	}
	// A slow acknowledgement can span several ticks. Send up to a second
	// of overdue samples together so one-frame spikes survive broker delays.
	for elapsed := time.Duration(0); ; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.Done():
			return fmt.Errorf("MQTT connection closed")
		case err := <-reports:
			return err
		case <-time.After(time.Until(start.Add(elapsed))):
		}
		if o.Duration > 0 && elapsed >= o.Duration {
			return nil
		}
		through := min(time.Since(start), elapsed+time.Second-d.period)
		var b batch
		frames := 0
		for elapsed <= through && (o.Duration == 0 || elapsed < o.Duration) {
			b.sample(start.Add(elapsed), elapsed, d)
			frames++
			elapsed += d.period
		}
		payload, err := json.Marshal(b)
		if err != nil {
			return err
		}
		ack, err := c.Publish(ctx, &paho.Publish{Topic: prefix + "signals", QoS: 1, Payload: payload})
		if err != nil {
			return fmt.Errorf("MQTT publish: %w", err)
		}
		if ack.ReasonCode != 0 {
			return fmt.Errorf("MQTT publish reason %#x; check the ingest subscription", ack.ReasonCode)
		}
		count += frames
		if o.progress != nil {
			o.progress(len(b.Signals))
		}
	}
}
