// Package queue runs jobs from the catalog in pkg/jobs over Kafka. Each kind
// has a topic, keyed so jobs with the same key share a partition, and a retry
// topic where failed attempts wait out their backoff. Every attempt is
// recorded in the jobs schema, which is what admin shows.
package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/plain"
)

// Message is what travels through Kafka. Attempt starts at 1; RunAfter is
// set only on retries.
type Message struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Key        string          `json:"key"`
	Payload    json.RawMessage `json:"payload"`
	Attempt    int             `json:"attempt"`
	Origin     string          `json:"origin"`
	EnqueuedAt time.Time       `json:"enqueued_at"`
	RunAfter   *time.Time      `json:"run_after,omitempty"`
}

type Config struct {
	Brokers  []string
	Username string
	Password string

	// Service names who enqueues and works jobs through this client.
	Service string
}

// Client enqueues jobs. A Worker uses one to run them as well.
type Client struct {
	cfg      Config
	instance string
	cl       *kgo.Client
	adm      *kadm.Client

	mu    sync.Mutex
	ready map[string]bool
}

func NewClient(cfg Config) (*Client, error) {
	if len(cfg.Brokers) == 0 || cfg.Service == "" {
		return nil, errors.New("jobs: brokers and service are required")
	}
	instance, err := instanceName(cfg.Service)
	if err != nil {
		return nil, err
	}
	cl, err := kgo.NewClient(cfg.options("jobs-" + instance)...)
	if err != nil {
		return nil, fmt.Errorf("jobs: start kafka client: %w", err)
	}
	return &Client{cfg: cfg, instance: instance, cl: cl, adm: kadm.NewClient(cl), ready: map[string]bool{}}, nil
}

func (cfg Config) options(clientID string, extra ...kgo.Opt) []kgo.Opt {
	opts := []kgo.Opt{
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(clientID),
		kgo.ProducerLinger(0),
	}
	if cfg.Username != "" {
		opts = append(opts, kgo.SASL(plain.Auth{User: cfg.Username, Pass: cfg.Password}.AsMechanism()))
	}
	return append(opts, extra...)
}

// instanceName is unique per process, so a restarted pod with the same
// hostname is not mistaken for the one that left runs unfinished.
func instanceName(service string) (string, error) {
	host, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("jobs: hostname: %w", err)
	}
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("jobs: instance suffix: %w", err)
	}
	return service + "-" + host + "-" + hex.EncodeToString(b), nil
}

func (c *Client) Close() { c.cl.Close() }

// Enqueue adds a job and returns its ID. Jobs with the same key run one at a
// time, in order, and kinds that merge may run several of them as one.
func (c *Client) Enqueue(ctx context.Context, kind, key string, payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("jobs: encode %s payload: %w", kind, err)
	}
	m := Message{ID: id.New(id.Job), Kind: kind, Key: key, Payload: raw, Attempt: 1, Origin: c.cfg.Service, EnqueuedAt: time.Now().UTC()}
	if err := c.send(ctx, m, false); err != nil {
		return "", err
	}
	return m.ID, nil
}

func (c *Client) send(ctx context.Context, m Message, retry bool) error {
	k, ok := jobs.Lookup(m.Kind)
	if !ok {
		return fmt.Errorf("jobs: unknown kind %q", m.Kind)
	}
	if err := c.ensure(ctx, k); err != nil {
		return err
	}
	value, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("jobs: encode %s: %w", m.Kind, err)
	}
	topic := k.Topic()
	if retry {
		topic = k.RetryTopic()
	}
	r := &kgo.Record{Topic: topic, Value: value}
	if m.Key != "" {
		r.Key = []byte(m.Key)
	}
	if err := c.cl.ProduceSync(ctx, r).FirstErr(); err != nil {
		return fmt.Errorf("jobs: produce %s: %w", m.Kind, err)
	}
	return nil
}

// ensure creates the kind's topics the first time this process uses them.
// Topics are never created implicitly, since the broker refuses to.
func (c *Client) ensure(ctx context.Context, k jobs.Kind) error {
	c.mu.Lock()
	done := c.ready[k.Name]
	c.mu.Unlock()
	if done {
		return nil
	}
	for topic, partitions := range map[string]int32{k.Topic(): max(k.Partitions, 1), k.RetryTopic(): 1} {
		resp, err := c.adm.CreateTopic(ctx, partitions, -1, nil, topic)
		if err == nil {
			err = resp.Err
		}
		if err != nil && !errors.Is(err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("jobs: create topic %s: %w", topic, err)
		}
	}
	c.mu.Lock()
	c.ready[k.Name] = true
	c.mu.Unlock()
	return nil
}
