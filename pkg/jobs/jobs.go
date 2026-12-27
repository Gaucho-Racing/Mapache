// Package jobs is the catalog of background jobs. Each kind has one owning
// service that consumes it from Kafka; any service may enqueue it. The
// runtime lives in pkg/jobs/queue, so readers such as admin can use the
// catalog without a Kafka client.
package jobs

import "time"

type Kind struct {
	Name        string
	Service     string
	Description string

	// MaxAttempts counts the first try. After the last one fails the job is
	// dead and waits in admin to be requeued or discarded.
	MaxAttempts int

	// Backoff is the wait before the first retry, doubling per attempt up to
	// MaxBackoff.
	Backoff    time.Duration
	MaxBackoff time.Duration

	// Timeout bounds one attempt.
	Timeout time.Duration

	// Partitions caps how many jobs of this kind run at once across every
	// replica. Jobs with the same key always share a partition, so they never
	// run concurrently and run in the order they were enqueued.
	Partitions int32

	// Every runs the kind on a schedule when set. Exactly one replica
	// enqueues each scheduled run.
	Every time.Duration
}

const (
	Prune            = "jobs.prune"
	InferSessions    = "sessions.infer"
	TranscodeSegment = "media.transcode_segment"
)

// RunRetention is how long finished runs stay visible. Dead runs nobody has
// dealt with are kept until someone does.
const RunRetention = 14 * 24 * time.Hour

var Catalog = []Kind{
	{
		Name:        Prune,
		Service:     "sessions",
		Description: "Deletes finished job runs older than 14 days",
		MaxAttempts: 3,
		Backoff:     time.Minute,
		MaxBackoff:  10 * time.Minute,
		Timeout:     5 * time.Minute,
		Partitions:  1,
		Every:       time.Hour,
	},
	{
		Name:        InferSessions,
		Service:     "sessions",
		Description: "Detects a vehicle's sessions from its data, keyed by vehicle",
		MaxAttempts: 5,
		Backoff:     30 * time.Second,
		MaxBackoff:  10 * time.Minute,
		Timeout:     10 * time.Minute,
		Partitions:  4,
	},
	{
		Name:        TranscodeSegment,
		Service:     "transcoder",
		Description: "Encodes one video segment into the video's lower quality renditions, keyed by segment",
		MaxAttempts: 3,
		Backoff:     30 * time.Second,
		MaxBackoff:  5 * time.Minute,
		Timeout:     5 * time.Minute,
		Partitions:  16,
	},
}

// InferSessionsPayload asks for a vehicle's sessions to be detected again
// over a range of its data, or over all of it when Full is set.
type InferSessionsPayload struct {
	OrgID     string     `json:"org_id"`
	VehicleID string     `json:"vehicle_id"`
	From      *time.Time `json:"from,omitempty"`
	To        *time.Time `json:"to,omitempty"`
	Full      bool       `json:"full,omitempty"`
}

// TranscodeSegmentPayload names one uploaded segment of a video.
type TranscodeSegmentPayload struct {
	VideoID string `json:"video_id"`
	Seq     int    `json:"seq"`
}

func Lookup(name string) (Kind, bool) {
	for _, k := range Catalog {
		if k.Name == name {
			return k, true
		}
	}
	return Kind{}, false
}

func (k Kind) Topic() string      { return "jobs." + k.Name }
func (k Kind) RetryTopic() string { return k.Topic() + ".retry" }
func (k Kind) Group() string      { return k.Topic() }
func (k Kind) RetryGroup() string { return k.RetryTopic() }

// BackoffFor is the wait before attempt n+1, after attempt n failed.
func (k Kind) BackoffFor(attempt int) time.Duration {
	wait := k.Backoff
	for i := 1; i < attempt && wait < k.MaxBackoff; i++ {
		wait *= 2
	}
	return min(wait, k.MaxBackoff)
}
