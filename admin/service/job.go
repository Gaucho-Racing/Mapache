package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/model"
)

// WorkerAlive is how recently a worker must have reported to count as
// running; workers report every 10 seconds.
const WorkerAlive = 30 * time.Second

var JobStatuses = []model.JobStatus{model.JobRunning, model.JobSucceeded, model.JobFailed, model.JobDead, model.JobAbandoned}

type JobKind struct {
	jobs.Kind
	Schedule *model.JobSchedule

	Workers  int64
	Backlog  int64
	Retrying int64

	// Over the last 24 hours.
	Succeeded int64
	Failed    int64
	Abandoned int64
	Running   int64
	P50       *float64
	P95       *float64

	// Dead runs nobody has requeued or discarded yet, of any age.
	Dead int64

	LastStatus    *model.JobStatus
	LastStartedAt *time.Time
}

func (k JobKind) Paused() bool { return k.Schedule != nil && k.Schedule.PausedAt != nil }

func seconds(v *float64) string {
	if v == nil {
		return ""
	}
	return (time.Duration(*v * float64(time.Second))).Round(time.Millisecond).String()
}

func (k JobKind) P50Text() string { return seconds(k.P50) }
func (k JobKind) P95Text() string { return seconds(k.P95) }

func ListJobKinds(ctx context.Context) ([]JobKind, error) {
	db := database.DB.WithContext(ctx)
	byName := map[string]*JobKind{}
	kinds := make([]JobKind, len(jobs.Catalog))
	for i, k := range jobs.Catalog {
		kinds[i] = JobKind{Kind: k}
		byName[k.Name] = &kinds[i]
	}

	var schedules []model.JobSchedule
	if err := db.Find(&schedules).Error; err != nil {
		return nil, fmt.Errorf("list job schedules: %w", err)
	}
	for _, s := range schedules {
		if k, ok := byName[s.Kind]; ok {
			k.Schedule = &s
		}
	}

	var workers []struct {
		Kind     string
		Workers  int64
		Backlog  int64
		Retrying int64
	}
	err := db.Raw(`
		SELECT kind, count(*) AS workers, max(backlog) AS backlog, max(retrying) AS retrying
		FROM jobs.workers WHERE last_seen_at > ? GROUP BY kind`, time.Now().Add(-WorkerAlive)).Scan(&workers).Error
	if err != nil {
		return nil, fmt.Errorf("list job workers: %w", err)
	}
	for _, w := range workers {
		if k, ok := byName[w.Kind]; ok {
			k.Workers, k.Backlog, k.Retrying = w.Workers, w.Backlog, w.Retrying
		}
	}

	var stats []struct {
		Kind      string
		Succeeded int64
		Failed    int64
		Abandoned int64
		Running   int64
		P50       *float64
		P95       *float64
	}
	err = db.Raw(`
		SELECT kind,
			count(*) FILTER (WHERE status = 'succeeded') AS succeeded,
			count(*) FILTER (WHERE status = 'failed') AS failed,
			count(*) FILTER (WHERE status = 'abandoned') AS abandoned,
			count(*) FILTER (WHERE status = 'running') AS running,
			percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM finished_at - started_at))
				FILTER (WHERE status = 'succeeded') AS p50,
			percentile_cont(0.95) WITHIN GROUP (ORDER BY extract(epoch FROM finished_at - started_at))
				FILTER (WHERE status = 'succeeded') AS p95
		FROM jobs.runs WHERE started_at > ? GROUP BY kind`, time.Now().Add(-24*time.Hour)).Scan(&stats).Error
	if err != nil {
		return nil, fmt.Errorf("job run stats: %w", err)
	}
	for _, s := range stats {
		if k, ok := byName[s.Kind]; ok {
			k.Succeeded, k.Failed, k.Abandoned, k.Running, k.P50, k.P95 = s.Succeeded, s.Failed, s.Abandoned, s.Running, s.P50, s.P95
		}
	}

	var dead []struct {
		Kind string
		Dead int64
	}
	err = db.Raw(`
		SELECT kind, count(*) AS dead FROM jobs.runs
		WHERE status = 'dead' AND requeued_at IS NULL AND discarded_at IS NULL GROUP BY kind`).Scan(&dead).Error
	if err != nil {
		return nil, fmt.Errorf("count dead jobs: %w", err)
	}
	for _, d := range dead {
		if k, ok := byName[d.Kind]; ok {
			k.Dead = d.Dead
		}
	}

	var last []struct {
		Kind      string
		Status    model.JobStatus
		StartedAt time.Time
	}
	err = db.Raw(`SELECT DISTINCT ON (kind) kind, status, started_at FROM jobs.runs ORDER BY kind, started_at DESC`).Scan(&last).Error
	if err != nil {
		return nil, fmt.Errorf("last job runs: %w", err)
	}
	for _, l := range last {
		if k, ok := byName[l.Kind]; ok {
			k.LastStatus, k.LastStartedAt = &l.Status, &l.StartedAt
		}
	}
	return kinds, nil
}

type JobRun struct {
	model.JobRun
}

func (r JobRun) Duration() string {
	end := time.Now()
	if r.FinishedAt != nil {
		end = *r.FinishedAt
	}
	return end.Sub(r.StartedAt).Round(time.Millisecond).String()
}

// Waited is how long the job sat in Kafka before this attempt started,
// counting any earlier attempts and their backoff.
func (r JobRun) Waited() string {
	return r.StartedAt.Sub(r.EnqueuedAt).Round(time.Millisecond).String()
}

func (r JobRun) Unresolved() bool {
	return r.Status == model.JobDead && r.RequeuedAt == nil && r.DiscardedAt == nil
}

func (r JobRun) PrettyPayload() string {
	var out bytes.Buffer
	if err := json.Indent(&out, r.Payload, "", "  "); err != nil {
		return string(r.Payload)
	}
	return out.String()
}

type JobRunFilter struct {
	Kind   string
	Status string
	Key    string
	JobID  string
}

func ListJobRuns(ctx context.Context, f JobRunFilter, page int) ([]JobRun, bool, error) {
	var rows []JobRun
	err := database.DB.WithContext(ctx).Raw(`
		SELECT * FROM jobs.runs
		WHERE (@kind = '' OR kind = @kind)
			AND (@status = '' OR status = @status)
			AND (@key = '' OR key = @key)
			AND (@job = '' OR job_id = @job)
		ORDER BY started_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("kind", f.Kind), sql.Named("status", f.Status), sql.Named("key", f.Key), sql.Named("job", f.JobID),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list job runs: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

// ListDeadJobs is every dead run still waiting for someone to requeue or
// discard it, newest first.
func ListDeadJobs(ctx context.Context) ([]JobRun, error) {
	var rows []JobRun
	err := database.DB.WithContext(ctx).Raw(`
		SELECT * FROM jobs.runs WHERE status = 'dead' AND requeued_at IS NULL AND discarded_at IS NULL
		ORDER BY finished_at DESC LIMIT ?`, PageSize).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list dead jobs: %w", err)
	}
	return rows, nil
}

func GetJobRun(ctx context.Context, runID string) (*JobRun, error) {
	var rows []JobRun
	if err := database.DB.WithContext(ctx).Raw(`SELECT * FROM jobs.runs WHERE id = ?`, runID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("get job run %s: %w", runID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

var ErrJobNotDead = errors.New("only dead jobs that are still waiting can be retried or discarded")

// RequeueJob asks the kind's worker to enqueue the dead job again; it picks
// the request up within about 10 seconds.
func RequeueJob(ctx context.Context, runID string) error {
	return resolveDead(ctx, runID, "requeue_requested_at")
}

func DiscardJob(ctx context.Context, runID string) error {
	return resolveDead(ctx, runID, "discarded_at")
}

func resolveDead(ctx context.Context, runID, column string) error {
	res := database.DB.WithContext(ctx).Exec(`
		UPDATE jobs.runs SET `+column+` = now()
		WHERE id = ? AND status = 'dead' AND requeue_requested_at IS NULL AND discarded_at IS NULL`, runID)
	if res.Error != nil {
		return fmt.Errorf("resolve dead job %s: %w", runID, res.Error)
	}
	if res.RowsAffected == 0 {
		if _, err := GetJobRun(ctx, runID); err != nil {
			return err
		}
		return ErrJobNotDead
	}
	return nil
}

var ErrNotScheduled = errors.New("this kind has no schedule yet; its worker creates one when it starts")

// RunScheduleNow makes the schedule due, so its worker enqueues a run on its
// next pass, within about 5 seconds, even while paused.
func RunScheduleNow(ctx context.Context, kind string) error {
	return updateSchedule(ctx, kind, `next_run_at = now(), paused_at = NULL`)
}

func PauseSchedule(ctx context.Context, kind string) error {
	return updateSchedule(ctx, kind, `paused_at = coalesce(paused_at, now())`)
}

func ResumeSchedule(ctx context.Context, kind string) error {
	return updateSchedule(ctx, kind, `paused_at = NULL`)
}

func updateSchedule(ctx context.Context, kind, set string) error {
	res := database.DB.WithContext(ctx).Exec(`UPDATE jobs.schedules SET `+set+`, updated_at = now() WHERE kind = ?`, kind)
	if res.Error != nil {
		return fmt.Errorf("update schedule of %s: %w", kind, res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotScheduled
	}
	return nil
}
