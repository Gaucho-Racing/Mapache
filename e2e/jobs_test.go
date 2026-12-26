package e2e

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"net/url"
	"testing"
	"time"
)

const pruneKind = "jobs.prune"

func newJobRunIDs() (runID, jobID string) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	suffix := hex.EncodeToString(b)
	return "jrn_e2e" + suffix, "job_e2e" + suffix
}

func insertFinishedRun(t *testing.T, status string, finishedAgo time.Duration) (runID, jobID string) {
	t.Helper()
	runID, jobID = newJobRunIDs()
	finished := time.Now().Add(-finishedAgo)
	_, err := db.Exec(`
		INSERT INTO jobs.runs (id, job_id, kind, attempt, status, payload, merged, origin, worker, error, enqueued_at, started_at, finished_at)
		VALUES ($1, $2, $3, 3, $4, '{}', 1, 'e2e', 'e2e', 'e2e failure', $5, $5, $5)`,
		runID, jobID, pruneKind, status, finished)
	if err != nil {
		t.Fatal(err)
	}
	return runID, jobID
}

func waitFor(t *testing.T, what string, timeout time.Duration, check func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		ok, err := check()
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", timeout, what)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func waitForPruneSchedule(t *testing.T) {
	t.Helper()
	waitFor(t, "the jobs.prune schedule", 60*time.Second, func() (bool, error) {
		var n int
		err := db.QueryRow(`SELECT count(*) FROM jobs.schedules WHERE kind = $1`, pruneKind).Scan(&n)
		return n == 1, err
	})
}

func adminPost(t *testing.T, path string) {
	t.Helper()
	if res := postForm(t, "/admin"+path, url.Values{}); res.Status != http.StatusSeeOther {
		t.Fatalf("POST %s: status %d: %s", path, res.Status, res.Body)
	}
}

func TestJobsRunNowPrunesOldRuns(t *testing.T) {
	waitForPruneSchedule(t)
	oldRun, _ := insertFinishedRun(t, "succeeded", 15*24*time.Hour)
	keptDead, _ := insertFinishedRun(t, "dead", 15*24*time.Hour)
	before := time.Now().Add(-time.Second)

	adminPost(t, "/jobs/kinds/"+pruneKind+"/pause")
	var paused bool
	if err := db.QueryRow(`SELECT paused_at IS NOT NULL FROM jobs.schedules WHERE kind = $1`, pruneKind).Scan(&paused); err != nil || !paused {
		t.Fatalf("schedule not paused (err %v)", err)
	}
	adminPost(t, "/jobs/kinds/"+pruneKind+"/resume")
	adminPost(t, "/jobs/kinds/"+pruneKind+"/run")

	waitFor(t, "a scheduled prune to succeed", 60*time.Second, func() (bool, error) {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM jobs.runs
			WHERE kind = $1 AND origin = 'schedule' AND status = 'succeeded' AND started_at > $2`,
			pruneKind, before).Scan(&n)
		return n > 0, err
	})

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM jobs.runs WHERE id = $1`, oldRun).Scan(&n); err != nil || n != 0 {
		t.Fatalf("old run still there (count %d, err %v)", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM jobs.runs WHERE id = $1`, keptDead).Scan(&n); err != nil || n != 1 {
		t.Fatalf("unresolved dead run was pruned (count %d, err %v)", n, err)
	}
	adminPost(t, "/jobs/runs/"+keptDead+"/discard")

	if res := call(t, http.MethodGet, "/admin/jobs", nil, ""); res.Status != http.StatusOK {
		t.Fatalf("jobs page: status %d", res.Status)
	}
}

func TestJobsRequeueDeadRun(t *testing.T) {
	waitForPruneSchedule(t)
	deadRun, jobID := insertFinishedRun(t, "dead", time.Minute)

	if res := call(t, http.MethodGet, "/admin/jobs/runs/"+deadRun, nil, ""); res.Status != http.StatusOK {
		t.Fatalf("run page: status %d", res.Status)
	}
	adminPost(t, "/jobs/runs/"+deadRun+"/requeue")

	waitFor(t, "the requeued job to succeed", 60*time.Second, func() (bool, error) {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM jobs.runs
			WHERE job_id = $1 AND id <> $2 AND origin = 'admin' AND attempt = 1 AND status = 'succeeded'`,
			jobID, deadRun).Scan(&n)
		return n == 1, err
	})

	var requeued sql.NullTime
	if err := db.QueryRow(`SELECT requeued_at FROM jobs.runs WHERE id = $1`, deadRun).Scan(&requeued); err != nil {
		t.Fatal(err)
	}
	if !requeued.Valid {
		t.Fatal("dead run not marked requeued")
	}

	res := postForm(t, "/admin/jobs/runs/"+deadRun+"/requeue", url.Values{})
	if res.Status != http.StatusConflict {
		t.Fatalf("second requeue: want 409, got %d", res.Status)
	}
}
