package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/valkey-io/valkey-go"
)

// LiveChannel is the Valkey channel a vehicle's readings are published on as
// soon as ingest accepts them, ahead of the ClickHouse insert.
func LiveChannel(orgID, vehicleID string) string {
	return "live:signals:" + orgID + ":" + vehicleID
}

// LiveMessage is everything one vehicle received since the last publish.
type LiveMessage struct {
	SentAt int64      `json:"sent_at"`
	Parts  []LivePart `json:"parts"`
}

// LivePart is one accepted message's readings as parallel arrays, with names
// and CAN schema IDs interned so a frame batch does not repeat them.
type LivePart struct {
	DeviceID string    `json:"device_id"`
	UploadID string    `json:"upload_id"`
	Names    []string  `json:"names"`
	Name     []uint32  `json:"name"`
	TS       []int64   `json:"ts"`
	Value    []float64 `json:"value"`
	Schemas  []string  `json:"schemas,omitempty"`
	Schema   []uint32  `json:"schema,omitempty"`
}

// Live publishes accepted readings to Valkey. It is best effort: when the
// queue is full or Valkey is down readings are dropped from the live feed,
// never from storage.
type Live struct {
	client  valkey.Client
	queue   chan Part
	dropped atomic.Int64
}

const liveQueue = 4096

func NewLive(client valkey.Client) *Live {
	return &Live{client: client, queue: make(chan Part, liveQueue)}
}

var live *Live

func SetLive(l *Live) { live = l }

// PublishLive queues a part for the live feed without blocking the caller.
func PublishLive(p Part) {
	if live == nil || p.Batch == nil || p.Batch.Len() == 0 {
		return
	}
	select {
	case live.queue <- p:
	default:
		live.dropped.Add(1)
	}
}

func (l *Live) Run(ctx context.Context) {
	report := time.NewTicker(time.Minute)
	defer report.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-report.C:
			if n := l.dropped.Swap(0); n > 0 {
				slog.Warn("live feed dropped messages because its queue was full", "messages", n)
			}
		case p := <-l.queue:
			parts := []Part{p}
		drain:
			for len(parts) < 256 {
				select {
				case p := <-l.queue:
					parts = append(parts, p)
				default:
					break drain
				}
			}
			l.publish(ctx, parts)
		}
	}
}

func (l *Live) publish(ctx context.Context, parts []Part) {
	byVehicle := map[string]*LiveMessage{}
	var order []string
	for _, p := range parts {
		ch := LiveChannel(p.Uploader.OrgID, p.Uploader.VehicleID)
		m := byVehicle[ch]
		if m == nil {
			m = &LiveMessage{}
			byVehicle[ch] = m
			order = append(order, ch)
		}
		b := p.Batch
		lp := LivePart{DeviceID: p.Uploader.DeviceID, UploadID: p.UploadID, Names: b.names, Name: b.name, TS: b.ts, Value: b.value}
		if len(b.schemas) > 0 {
			lp.Schemas, lp.Schema = append([]string{""}, b.schemas...), make([]uint32, b.Len())
			for i := range lp.Schema {
				if i < len(b.schema) {
					lp.Schema[i] = b.schema[i] + 1
				}
			}
		}
		m.Parts = append(m.Parts, lp)
	}
	cmds := make(valkey.Commands, 0, len(order))
	now := time.Now().UnixMicro()
	for _, ch := range order {
		m := byVehicle[ch]
		m.SentAt = now
		payload, err := json.Marshal(m)
		if err != nil {
			slog.Error("encode live readings", "error", err)
			continue
		}
		cmds = append(cmds, l.client.B().Publish().Channel(ch).Message(valkey.BinaryString(payload)).Build())
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	for _, res := range l.client.DoMulti(ctx, cmds...) {
		if err := res.Error(); err != nil {
			slog.Warn("publish live readings", "error", err)
			return
		}
	}
}
