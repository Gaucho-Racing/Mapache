package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Job is what a handler gets. Merged is how many queued jobs it stands for;
// handlers must be safe to run more than once, since Kafka delivers at least
// once.
type Job struct {
	ID         string
	Kind       string
	Key        string
	Payload    json.RawMessage
	Attempt    int
	Merged     int
	EnqueuedAt time.Time
}

type Handler func(ctx context.Context, job Job) error

// Merge folds the payload of a later job into an earlier one with the same
// key, so a burst of jobs runs once.
type Merge func(into, next json.RawMessage) (json.RawMessage, error)

type registration struct {
	kind   jobs.Kind
	handle Handler
	merge  Merge
}

// Worker runs the kinds its service owns.
type Worker struct {
	client   *Client
	store    store
	started  time.Time
	handlers []registration

	// Concurrency caps how many keys one batch runs at once.
	Concurrency int

	// Batch caps how many jobs one poll takes, which bounds how long a
	// replica holds them before others can rebalance.
	Batch int
}

func NewWorker(client *Client, db *sql.DB) *Worker {
	return &Worker{client: client, store: store{db: db}, started: time.Now(), Concurrency: 4, Batch: 256}
}

func (w *Worker) Handle(kind string, h Handler) { w.register(kind, h, nil) }

func (w *Worker) HandleMerged(kind string, h Handler, m Merge) { w.register(kind, h, m) }

func (w *Worker) register(kind string, h Handler, m Merge) {
	k, ok := jobs.Lookup(kind)
	if !ok {
		panic("jobs: unknown kind " + kind)
	}
	if k.Service != w.client.cfg.Service {
		panic(fmt.Sprintf("jobs: %s belongs to %s, not %s", kind, k.Service, w.client.cfg.Service))
	}
	w.handlers = append(w.handlers, registration{kind: k, handle: h, merge: m})
}

func (w *Worker) kinds() []string {
	names := make([]string, len(w.handlers))
	for i, r := range w.handlers {
		names[i] = r.kind.Name
	}
	return names
}

// Run consumes every registered kind until ctx is done. A job still running
// then is left uncommitted, so Kafka hands it to another worker.
func (w *Worker) Run(ctx context.Context) error {
	for _, r := range w.handlers {
		if err := w.client.ensure(ctx, r.kind); err != nil {
			return err
		}
		if r.kind.Every > 0 {
			if err := w.store.syncSchedule(ctx, r.kind); err != nil {
				return err
			}
		}
	}
	var wg sync.WaitGroup
	for _, r := range w.handlers {
		consumer, err := kgo.NewClient(w.client.cfg.options("jobs-"+w.client.instance,
			kgo.ConsumerGroup(r.kind.Group()),
			kgo.ConsumeTopics(r.kind.Topic()),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
			kgo.DisableAutoCommit(),
			kgo.BlockRebalanceOnPoll(),
			kgo.RebalanceTimeout(r.kind.Timeout+time.Minute),
		)...)
		if err != nil {
			return fmt.Errorf("jobs: start consumer for %s: %w", r.kind.Name, err)
		}
		retries, err := kgo.NewClient(w.client.cfg.options("jobs-"+w.client.instance+"-retry",
			kgo.ConsumerGroup(r.kind.RetryGroup()),
			kgo.ConsumeTopics(r.kind.RetryTopic()),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
			kgo.DisableAutoCommit(),
		)...)
		if err != nil {
			consumer.Close()
			return fmt.Errorf("jobs: start retry consumer for %s: %w", r.kind.Name, err)
		}
		wg.Go(func() {
			defer consumer.Close()
			w.consume(ctx, consumer, r)
		})
		wg.Go(func() {
			defer retries.Close()
			w.forwardRetries(ctx, retries, r.kind)
		})
	}
	wg.Go(func() { w.maintain(ctx) })
	slog.Info("jobs worker started", "instance", w.client.instance, "kinds", strings.Join(w.kinds(), ","))
	wg.Wait()

	leave, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.store.leave(leave, w.client.instance); err != nil {
		slog.Warn("jobs: could not remove worker heartbeat", "error", err)
	}
	return nil
}

func (w *Worker) consume(ctx context.Context, cl *kgo.Client, r registration) {
	for {
		fetches := cl.PollRecords(ctx, max(w.Batch, 1))
		if ctx.Err() != nil || fetches.IsClientClosed() {
			cl.AllowRebalance()
			return
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			slog.Warn("jobs: fetch failed", "topic", topic, "partition", partition, "error", err)
		})
		if records := fetches.Records(); len(records) > 0 {
			if err := w.process(ctx, cl, r, records); err != nil {
				cl.AllowRebalance()
				return
			}
			if err := cl.CommitUncommittedOffsets(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("jobs: commit failed", "kind", r.kind.Name, "error", err)
			}
		}
		cl.AllowRebalance()
	}
}

// process runs one batch. Messages with the same key stay in order and, for
// kinds that merge, run as one job. It only fails when ctx is done, leaving
// the batch uncommitted.
func (w *Worker) process(ctx context.Context, cl *kgo.Client, r registration, records []*kgo.Record) error {
	var order []string
	byKey := map[string][]Message{}
	for _, rec := range records {
		var m Message
		if err := json.Unmarshal(rec.Value, &m); err != nil || m.ID == "" {
			slog.Error("jobs: dropping malformed message", "topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset)
			continue
		}
		if _, seen := byKey[m.Key]; !seen {
			order = append(order, m.Key)
		}
		byKey[m.Key] = append(byKey[m.Key], m)
	}

	sem := make(chan struct{}, max(w.Concurrency, 1))
	errs := make(chan error, len(order))
	var wg sync.WaitGroup
	for _, key := range order {
		messages := byKey[key]
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			errs <- w.runKey(ctx, cl, r, messages)
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *Worker) runKey(ctx context.Context, cl *kgo.Client, r registration, messages []Message) error {
	if r.merge == nil || len(messages) == 1 {
		for _, m := range messages {
			if err := w.run(ctx, cl, r, jobOf(m), m.Origin); err != nil {
				return err
			}
		}
		return nil
	}
	job := jobOf(messages[0])
	for _, m := range messages[1:] {
		payload, err := r.merge(job.Payload, m.Payload)
		if err != nil {
			slog.Error("jobs: could not merge, running separately", "kind", r.kind.Name, "key", m.Key, "error", err)
			if err := w.run(ctx, cl, r, jobOf(m), m.Origin); err != nil {
				return err
			}
			continue
		}
		job.Payload = payload
		job.Merged++
		job.Attempt = max(job.Attempt, m.Attempt)
	}
	return w.run(ctx, cl, r, job, messages[0].Origin)
}

func jobOf(m Message) Job {
	return Job{ID: m.ID, Kind: m.Kind, Key: m.Key, Payload: m.Payload, Attempt: max(m.Attempt, 1), Merged: 1, EnqueuedAt: m.EnqueuedAt}
}

func (w *Worker) run(ctx context.Context, cl *kgo.Client, r registration, job Job, origin string) error {
	rec := run{ID: id.New(id.JobRun), Job: job, Origin: origin, Worker: w.client.instance, Started: time.Now().UTC()}
	if err := w.store.start(ctx, rec); err != nil {
		slog.Warn("jobs: could not record run start", "kind", job.Kind, "error", err)
	}

	attempt, cancel := context.WithTimeout(ctx, r.kind.Timeout)
	err := call(attempt, r.handle, job)
	cancel()
	finished := time.Now().UTC()
	rec.Finished = &finished

	if err != nil && ctx.Err() != nil {
		rec.Status = model.JobAbandoned
		rec.Error = ptr("the worker shut down before the job finished")
		w.record(context.Background(), rec, false)
		return ctx.Err()
	}
	if err == nil {
		rec.Status = model.JobSucceeded
		w.record(ctx, rec, false)
		return nil
	}

	rec.Error = ptr(err.Error())
	if job.Attempt < r.kind.MaxAttempts {
		runAfter := finished.Add(r.kind.BackoffFor(job.Attempt))
		retry := Message{ID: job.ID, Kind: job.Kind, Key: job.Key, Payload: job.Payload, Attempt: job.Attempt + 1,
			Origin: origin, EnqueuedAt: job.EnqueuedAt, RunAfter: &runAfter}
		if err := w.retryUntil(ctx, func() error { return w.client.send(ctx, retry, true) }); err != nil {
			return err
		}
		rec.Status = model.JobFailed
		w.record(ctx, rec, false)
		slog.Warn("jobs: attempt failed, will retry", "kind", job.Kind, "job", job.ID, "attempt", job.Attempt, "run_after", runAfter, "error", err)
		return nil
	}
	rec.Status = model.JobDead
	slog.Error("jobs: job is dead", "kind", job.Kind, "job", job.ID, "attempts", job.Attempt, "error", err)
	w.record(ctx, rec, true)
	return ctx.Err()
}

// record writes a finished run. A dead run must be written, since it holds
// the only copy of the job, so that keeps trying until ctx is done.
func (w *Worker) record(ctx context.Context, rec run, must bool) {
	if !must {
		if err := w.store.finish(ctx, rec); err != nil {
			slog.Warn("jobs: could not record run", "kind", rec.Job.Kind, "error", err)
		}
		return
	}
	_ = w.retryUntil(ctx, func() error { return w.store.finish(ctx, rec) })
}

func (w *Worker) retryUntil(ctx context.Context, f func() error) error {
	wait := time.Second
	for {
		err := f()
		if err == nil {
			return nil
		}
		slog.Warn("jobs: retrying", "error", err, "in", wait)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func call(ctx context.Context, h Handler, job Job) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return h(ctx, job)
}

// forwardRetries moves each failed attempt back to the kind's topic once its
// backoff has passed. The retry topic has one partition, so a long backoff
// can hold up a shorter one queued behind it, by at most MaxBackoff.
func (w *Worker) forwardRetries(ctx context.Context, cl *kgo.Client, k jobs.Kind) {
	for {
		fetches := cl.PollRecords(ctx, 64)
		if ctx.Err() != nil || fetches.IsClientClosed() {
			return
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			slog.Warn("jobs: fetch failed", "topic", topic, "partition", partition, "error", err)
		})
		for _, rec := range fetches.Records() {
			var m Message
			if err := json.Unmarshal(rec.Value, &m); err != nil || m.ID == "" {
				slog.Error("jobs: dropping malformed retry", "kind", k.Name, "offset", rec.Offset)
			} else {
				if m.RunAfter != nil {
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Until(*m.RunAfter)):
					}
				}
				m.RunAfter = nil
				if err := w.retryUntil(ctx, func() error { return w.client.send(ctx, m, false) }); err != nil {
					return
				}
			}
			if err := cl.CommitRecords(ctx, rec); err != nil && ctx.Err() == nil {
				slog.Warn("jobs: commit failed", "kind", k.Name, "error", err)
			}
		}
	}
}

func (w *Worker) maintain(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	kinds := w.kinds()
	var scheduled []string
	for _, r := range w.handlers {
		if r.kind.Every > 0 {
			scheduled = append(scheduled, r.kind.Name)
		}
	}
	for n := 0; ; n++ {
		if len(scheduled) > 0 {
			err := w.store.claimDue(ctx, scheduled, func(kind string) error {
				m := Message{ID: id.New(id.Job), Kind: kind, Payload: json.RawMessage("{}"), Attempt: 1, Origin: "schedule", EnqueuedAt: time.Now().UTC()}
				return w.client.send(ctx, m, false)
			})
			if err != nil && ctx.Err() == nil {
				slog.Warn("jobs: schedules", "error", err)
			}
		}
		if n%2 == 0 {
			w.heartbeat(ctx)
			err := w.store.claimRequeues(ctx, kinds, func(d deadRun) error {
				m := Message{ID: d.JobID, Kind: d.Kind, Key: d.Key, Payload: d.Payload, Attempt: 1, Origin: "admin", EnqueuedAt: time.Now().UTC()}
				return w.client.send(ctx, m, false)
			})
			if err != nil && ctx.Err() == nil {
				slog.Warn("jobs: requeues", "error", err)
			}
			if err := w.store.abandonOrphans(ctx, kinds); err != nil && ctx.Err() == nil {
				slog.Warn("jobs: orphaned runs", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (w *Worker) heartbeat(ctx context.Context) {
	groups := make([]string, 0, 2*len(w.handlers))
	for _, r := range w.handlers {
		groups = append(groups, r.kind.Group(), r.kind.RetryGroup())
	}
	lags, err := w.client.adm.Lag(ctx, groups...)
	if err != nil && ctx.Err() == nil {
		slog.Warn("jobs: could not read consumer lag", "error", err)
	}
	total := func(group string) int64 {
		l, ok := lags[group]
		if !ok || l.Error() != nil {
			return 0
		}
		return l.Lag.Total()
	}
	for _, r := range w.handlers {
		err := w.store.heartbeat(ctx, w.client.instance, w.client.cfg.Service, w.started, r.kind.Name,
			total(r.kind.Group()), total(r.kind.RetryGroup()))
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("jobs: heartbeat", "error", err)
		}
	}
}

func ptr[T any](v T) *T { return &v }
