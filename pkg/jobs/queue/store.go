package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/model"
)

type run struct {
	ID       string
	Job      Job
	Origin   string
	Worker   string
	Started  time.Time
	Status   model.JobStatus
	Error    *string
	Finished *time.Time
}

type store struct {
	db *sql.DB
}

func payloadOrEmpty(p json.RawMessage) []byte {
	if len(p) == 0 {
		return []byte("{}")
	}
	return p
}

func (s store) start(ctx context.Context, r run) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs.runs (id, job_id, kind, key, attempt, status, payload, merged, origin, worker, enqueued_at, started_at)
		VALUES ($1, $2, $3, $4, $5, 'running', $6, $7, $8, $9, $10, $11)`,
		r.ID, r.Job.ID, r.Job.Kind, r.Job.Key, r.Job.Attempt, payloadOrEmpty(r.Job.Payload), r.Job.Merged,
		r.Origin, r.Worker, r.Job.EnqueuedAt, r.Started)
	if err != nil {
		return fmt.Errorf("record start of %s: %w", r.ID, err)
	}
	return nil
}

// finish writes the whole row, so a run whose start could not be recorded
// still shows up once it ends.
func (s store) finish(ctx context.Context, r run) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs.runs (id, job_id, kind, key, attempt, status, payload, merged, origin, worker, error,
			enqueued_at, started_at, finished_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status, error = EXCLUDED.error, finished_at = EXCLUDED.finished_at`,
		r.ID, r.Job.ID, r.Job.Kind, r.Job.Key, r.Job.Attempt, string(r.Status), payloadOrEmpty(r.Job.Payload), r.Job.Merged,
		r.Origin, r.Worker, r.Error, r.Job.EnqueuedAt, r.Started, r.Finished)
	if err != nil {
		return fmt.Errorf("record end of %s: %w", r.ID, err)
	}
	return nil
}

func (s store) syncSchedule(ctx context.Context, k jobs.Kind) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs.schedules (kind, every_seconds, next_run_at) VALUES ($1, $2, now())
		ON CONFLICT (kind) DO UPDATE SET
			every_seconds = EXCLUDED.every_seconds,
			next_run_at = LEAST(jobs.schedules.next_run_at, now() + make_interval(secs => EXCLUDED.every_seconds)),
			updated_at = now()`,
		k.Name, int(k.Every.Seconds()))
	if err != nil {
		return fmt.Errorf("sync schedule of %s: %w", k.Name, err)
	}
	return nil
}

// claimDue enqueues every due schedule among kinds. The row lock keeps two
// replicas from enqueueing the same run, and a failed enqueue leaves the
// schedule due for the next pass.
func (s store) claimDue(ctx context.Context, kinds []string, enqueue func(kind string) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("claim schedules: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `
		SELECT kind FROM jobs.schedules
		WHERE kind = ANY($1) AND paused_at IS NULL AND next_run_at <= now()
		FOR UPDATE SKIP LOCKED`, kinds)
	if err != nil {
		return fmt.Errorf("claim schedules: %w", err)
	}
	var due []string
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			rows.Close()
			return fmt.Errorf("claim schedules: %w", err)
		}
		due = append(due, kind)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("claim schedules: %w", err)
	}
	for _, kind := range due {
		if err := enqueue(kind); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE jobs.schedules
			SET next_run_at = now() + make_interval(secs => every_seconds), last_enqueued_at = now(), updated_at = now()
			WHERE kind = $1`, kind); err != nil {
			return fmt.Errorf("advance schedule of %s: %w", kind, err)
		}
	}
	return tx.Commit()
}

type deadRun struct {
	ID      string
	JobID   string
	Kind    string
	Key     string
	Payload json.RawMessage
}

// claimRequeues hands dead runs that admin asked to retry to enqueue, and
// marks each one requeued once it is back in Kafka.
func (s store) claimRequeues(ctx context.Context, kinds []string, enqueue func(deadRun) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("claim requeues: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `
		SELECT id, job_id, kind, key, payload FROM jobs.runs
		WHERE kind = ANY($1) AND requeue_requested_at IS NOT NULL AND requeued_at IS NULL AND discarded_at IS NULL
		FOR UPDATE SKIP LOCKED`, kinds)
	if err != nil {
		return fmt.Errorf("claim requeues: %w", err)
	}
	var claimed []deadRun
	for rows.Next() {
		var d deadRun
		if err := rows.Scan(&d.ID, &d.JobID, &d.Kind, &d.Key, &d.Payload); err != nil {
			rows.Close()
			return fmt.Errorf("claim requeues: %w", err)
		}
		claimed = append(claimed, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("claim requeues: %w", err)
	}
	for _, d := range claimed {
		if err := enqueue(d); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE jobs.runs SET requeued_at = now() WHERE id = $1`, d.ID); err != nil {
			return fmt.Errorf("mark %s requeued: %w", d.ID, err)
		}
	}
	return tx.Commit()
}

func (s store) heartbeat(ctx context.Context, instance, service string, started time.Time, kind string, backlog, retrying int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs.workers (instance, kind, service, started_at, last_seen_at, backlog, retrying)
		VALUES ($1, $2, $3, $4, now(), $5, $6)
		ON CONFLICT (instance, kind) DO UPDATE SET last_seen_at = now(), backlog = EXCLUDED.backlog, retrying = EXCLUDED.retrying`,
		instance, kind, service, started, max(backlog, 0), max(retrying, 0))
	if err != nil {
		return fmt.Errorf("heartbeat for %s: %w", kind, err)
	}
	return nil
}

// abandonOrphans closes runs left running by workers that stopped reporting,
// whose jobs Kafka has already handed to another worker.
func (s store) abandonOrphans(ctx context.Context, kinds []string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE jobs.runs SET status = 'abandoned', finished_at = now(), error = 'the worker stopped before the job finished'
		WHERE status = 'running' AND kind = ANY($1) AND started_at < now() - interval '1 minute'
			AND worker NOT IN (SELECT instance FROM jobs.workers WHERE last_seen_at > now() - interval '1 minute')`, kinds)
	if err != nil {
		return fmt.Errorf("abandon orphaned runs: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM jobs.workers WHERE last_seen_at < now() - interval '1 day'`)
	if err != nil {
		return fmt.Errorf("forget old workers: %w", err)
	}
	return nil
}

func (s store) leave(ctx context.Context, instance string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM jobs.workers WHERE instance = $1`, instance)
	return err
}

// Prune deletes finished runs past jobs.RunRetention. Dead runs stay until
// someone requeues or discards them.
func Prune(db *sql.DB) Handler {
	return func(ctx context.Context, _ Job) error {
		_, err := db.ExecContext(ctx, `
			DELETE FROM jobs.runs
			WHERE finished_at < $1 AND (status <> 'dead' OR requeued_at IS NOT NULL OR discarded_at IS NOT NULL)`,
			time.Now().Add(-jobs.RunRetention))
		if err != nil {
			return fmt.Errorf("prune job runs: %w", err)
		}
		return nil
	}
}
