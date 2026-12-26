package model

import (
	"encoding/json"
	"time"
)

type JobStatus string

const (
	JobRunning   JobStatus = "running"
	JobSucceeded JobStatus = "succeeded"
	JobFailed    JobStatus = "failed"
	JobDead      JobStatus = "dead"
	JobAbandoned JobStatus = "abandoned"
)

// JobRun is one attempt at a job. Merged counts the queued jobs with the same
// key that ran together as this one.
type JobRun struct {
	ID                 string          `json:"id" gorm:"primaryKey"`
	JobID              string          `json:"job_id"`
	Kind               string          `json:"kind"`
	Key                string          `json:"key"`
	Attempt            int             `json:"attempt"`
	Status             JobStatus       `json:"status"`
	Payload            json.RawMessage `json:"payload" gorm:"type:jsonb"`
	Merged             int             `json:"merged"`
	Origin             string          `json:"origin"`
	Worker             string          `json:"worker"`
	Error              *string         `json:"error"`
	EnqueuedAt         time.Time       `json:"enqueued_at"`
	StartedAt          time.Time       `json:"started_at"`
	FinishedAt         *time.Time      `json:"finished_at"`
	RequeueRequestedAt *time.Time      `json:"requeue_requested_at"`
	RequeuedAt         *time.Time      `json:"requeued_at"`
	DiscardedAt        *time.Time      `json:"discarded_at"`
}

func (JobRun) TableName() string { return "jobs.runs" }

type JobSchedule struct {
	Kind           string     `json:"kind" gorm:"primaryKey"`
	EverySeconds   int        `json:"every_seconds"`
	NextRunAt      time.Time  `json:"next_run_at"`
	LastEnqueuedAt *time.Time `json:"last_enqueued_at"`
	PausedAt       *time.Time `json:"paused_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (JobSchedule) TableName() string { return "jobs.schedules" }

// JobWorker is one process consuming one kind, as of its last heartbeat.
// Backlog and Retrying are its consumer groups' lag.
type JobWorker struct {
	Instance   string    `json:"instance" gorm:"primaryKey"`
	Kind       string    `json:"kind" gorm:"primaryKey"`
	Service    string    `json:"service"`
	StartedAt  time.Time `json:"started_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Backlog    int64     `json:"backlog"`
	Retrying   int64     `json:"retrying"`
}

func (JobWorker) TableName() string { return "jobs.workers" }
