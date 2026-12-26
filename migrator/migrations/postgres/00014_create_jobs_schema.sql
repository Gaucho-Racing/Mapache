-- +goose Up
CREATE SCHEMA jobs;

-- One row per attempt at a job. A job is one Kafka message, or several with
-- the same key merged into one run. A failed attempt goes back to Kafka for
-- another try; the last one allowed becomes dead and keeps its payload here
-- until someone requeues or discards it from admin.
CREATE TABLE jobs.runs (
    id                   text        PRIMARY KEY CHECK (id LIKE 'jrn\_%'),
    job_id               text        NOT NULL CHECK (job_id LIKE 'job\_%'),
    kind                 text        NOT NULL,
    key                  text        NOT NULL DEFAULT '',
    attempt              integer     NOT NULL CHECK (attempt >= 1),
    status               text        NOT NULL CHECK (status IN ('running', 'succeeded', 'failed', 'dead', 'abandoned')),
    payload              jsonb       NOT NULL,
    merged               integer     NOT NULL DEFAULT 1 CHECK (merged >= 1),
    origin               text        NOT NULL,
    worker               text        NOT NULL,
    error                text,
    enqueued_at          timestamptz NOT NULL,
    started_at           timestamptz NOT NULL,
    finished_at          timestamptz,
    requeue_requested_at timestamptz,
    requeued_at          timestamptz,
    discarded_at         timestamptz,
    CONSTRAINT runs_finished_after_started CHECK (finished_at IS NULL OR finished_at >= started_at),
    CONSTRAINT runs_running_unfinished CHECK ((status = 'running') = (finished_at IS NULL)),
    CONSTRAINT runs_resolve_dead_only CHECK (
        status = 'dead' OR (requeue_requested_at IS NULL AND requeued_at IS NULL AND discarded_at IS NULL)
    )
);

CREATE INDEX runs_started_at_idx ON jobs.runs (started_at DESC);
CREATE INDEX runs_kind_started_at_idx ON jobs.runs (kind, started_at DESC);
CREATE INDEX runs_job_idx ON jobs.runs (job_id);
CREATE INDEX runs_dead_idx ON jobs.runs (kind) WHERE status = 'dead' AND requeued_at IS NULL AND discarded_at IS NULL;
CREATE INDEX runs_requeue_idx ON jobs.runs (kind) WHERE requeue_requested_at IS NOT NULL AND requeued_at IS NULL;
CREATE INDEX runs_running_idx ON jobs.runs (worker) WHERE status = 'running';

-- Kinds that run on an interval. The worker that handles a kind keeps its
-- row in step with the code; admin pauses it or asks for a run now by
-- moving next_run_at.
CREATE TABLE jobs.schedules (
    kind             text        PRIMARY KEY,
    every_seconds    integer     NOT NULL CHECK (every_seconds > 0),
    next_run_at      timestamptz NOT NULL,
    last_enqueued_at timestamptz,
    paused_at        timestamptz,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- Each worker process reports in for every kind it handles, with how far
-- behind its consumer group is.
CREATE TABLE jobs.workers (
    instance     text        NOT NULL,
    kind         text        NOT NULL,
    service      text        NOT NULL,
    started_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    backlog      bigint      NOT NULL DEFAULT 0 CHECK (backlog >= 0),
    retrying     bigint      NOT NULL DEFAULT 0 CHECK (retrying >= 0),
    PRIMARY KEY (instance, kind)
);

-- +goose Down
DROP TABLE jobs.workers;
DROP TABLE jobs.schedules;
DROP TABLE jobs.runs;
DROP SCHEMA jobs;
