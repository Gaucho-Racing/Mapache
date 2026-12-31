package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/valkey-io/valkey-go"
)

// liveMessage mirrors what ingest publishes for a vehicle; see ingest's
// service.LiveMessage.
type liveMessage struct {
	SentAt int64      `json:"sent_at"`
	Parts  []livePart `json:"parts"`
	// receivedAt is when this replica decoded it, in unix microseconds.
	receivedAt int64
}

type livePart struct {
	DeviceID string    `json:"device_id"`
	UploadID string    `json:"upload_id"`
	Names    []string  `json:"names"`
	Name     []uint32  `json:"name"`
	TS       []int64   `json:"ts"`
	Value    []float64 `json:"value"`
	Schemas  []string  `json:"schemas"`
	Schema   []uint32  `json:"schema"`
}

func (p *livePart) reading(i int) Reading {
	r := Reading{Name: p.Names[p.Name[i]], TS: p.TS[i], Value: p.Value[i], DeviceID: p.DeviceID, UploadID: p.UploadID}
	if i < len(p.Schema) && int(p.Schema[i]) < len(p.Schemas) {
		r.SchemaID = p.Schemas[p.Schema[i]]
	}
	return r
}

func liveChannel(orgID, vehicleID string) string {
	return "live:signals:" + orgID + ":" + vehicleID
}

// Hub shares one Valkey subscription per vehicle between every live query
// on this replica that reads it.
type Hub struct {
	client valkey.Client
	mu     sync.Mutex
	feeds  map[string]*feed
}

type feed struct {
	mu      sync.RWMutex
	subs    map[chan *liveMessage]struct{}
	cancel  context.CancelFunc
	ready   chan struct{}
	once    sync.Once
	dropped atomic.Int64
}

func NewHub(client valkey.Client) *Hub {
	return &Hub{client: client, feeds: map[string]*feed{}}
}

// Join delivers the vehicle's live readings to inbox from the moment it
// returns until leave is called. Messages that arrive while inbox is full
// are dropped.
func (h *Hub) Join(ctx context.Context, orgID, vehicleID string, inbox chan *liveMessage) (leave func(), err error) {
	ch := liveChannel(orgID, vehicleID)
	h.mu.Lock()
	f := h.feeds[ch]
	if f == nil {
		fctx, cancel := context.WithCancel(context.Background())
		f = &feed{subs: map[chan *liveMessage]struct{}{}, cancel: cancel, ready: make(chan struct{})}
		h.feeds[ch] = f
		go h.run(fctx, ch, f)
	}
	f.mu.Lock()
	f.subs[inbox] = struct{}{}
	f.mu.Unlock()
	h.mu.Unlock()

	leave = func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		f.mu.Lock()
		delete(f.subs, inbox)
		empty := len(f.subs) == 0
		f.mu.Unlock()
		if empty && h.feeds[ch] == f {
			delete(h.feeds, ch)
			f.cancel()
		}
	}
	select {
	case <-f.ready:
		return leave, nil
	case <-time.After(5 * time.Second):
		leave()
		return nil, errLiveUnavailable
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}

func (h *Hub) run(ctx context.Context, ch string, f *feed) {
	hooked := valkey.WithOnSubscriptionHook(ctx, func(s valkey.PubSubSubscription) {
		if s.Kind == "subscribe" {
			f.once.Do(func() { close(f.ready) })
		}
	})
	report := time.NewTicker(time.Minute)
	defer report.Stop()
	for attempt := 0; ctx.Err() == nil; attempt++ {
		err := h.client.Receive(hooked, h.client.B().Subscribe().Channel(ch).Build(), func(m valkey.PubSubMessage) {
			var msg liveMessage
			if err := json.Unmarshal([]byte(m.Message), &msg); err != nil {
				slog.Warn("decode live readings", "channel", ch, "error", err)
				return
			}
			msg.receivedAt = time.Now().UnixMicro()
			f.mu.RLock()
			for inbox := range f.subs {
				select {
				case inbox <- &msg:
				default:
					f.dropped.Add(1)
				}
			}
			f.mu.RUnlock()
		})
		if ctx.Err() != nil {
			return
		}
		slog.Warn("live subscription ended, resubscribing", "channel", ch, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(time.Duration(attempt+1)*200*time.Millisecond, 5*time.Second)):
		case <-report.C:
		}
		if n := f.dropped.Swap(0); n > 0 {
			slog.Warn("live queries fell behind and dropped messages", "channel", ch, "messages", n)
		}
	}
}
