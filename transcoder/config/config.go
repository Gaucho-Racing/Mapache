package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type ServiceInfo struct {
	Name    string
	Version string
}

func (s ServiceInfo) FormattedNameWithVersion() string {
	return fmt.Sprintf("%s v%s", s.Name, s.Version)
}

func (s ServiceInfo) PathPrefix() string {
	return strings.ToLower(s.Name)
}

var Service = ServiceInfo{
	Name:    "Transcoder",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")
var DatabaseURL = os.Getenv("DATABASE_URL")

// KafkaBrokers is Kafka's internal listener, which carries the transcoding
// jobs. KafkaPassword is the SASL/PLAIN password of the transcoder user there.
var KafkaBrokers = os.Getenv("TRANSCODER_KAFKA_BROKERS")
var KafkaPassword = os.Getenv("TRANSCODER_KAFKA_PASSWORD")

const KafkaUsername = "transcoder"

// The bucket media stores videos in; the transcoder reads segments from it
// and writes renditions next to them.
var S3Bucket = os.Getenv("MEDIA_S3_BUCKET")
var S3Region = os.Getenv("MEDIA_S3_REGION")
var S3Endpoint = os.Getenv("MEDIA_S3_ENDPOINT")
var S3AccessKeyID = os.Getenv("MEDIA_S3_ACCESS_KEY_ID")
var S3SecretAccessKey = os.Getenv("MEDIA_S3_SECRET_ACCESS_KEY")

// Concurrency is how many segments one replica encodes at once, and Threads
// how many threads each encode may use (0 lets ffmpeg decide).
var Concurrency = 1
var Threads = 0

// MaxQueued bounds how many segments wait in the queue at once, so newly
// recorded footage never queues behind a long backfill.
var MaxQueued = 32

// VAAPIDevice is the GPU render node new videos are encoded on, such as
// /dev/dri/renderD128. Without one every video is encoded in software.
var VAAPIDevice = os.Getenv("TRANSCODER_VAAPI_DEVICE")

// WorkDir holds each segment's files while it is encoded.
var WorkDir = os.Getenv("TRANSCODER_WORK_DIR")

const PollInterval = 5 * time.Second

// RequeueAfter is how long a queued segment may go unfinished before it is
// queued again, in case its job was lost.
const RequeueAfter = time.Hour

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 20

func IsProduction() bool {
	return Env == "PROD"
}
