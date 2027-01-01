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
	Name:    "Media",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")
var DatabaseURL = os.Getenv("DATABASE_URL")

// AuthServiceURL is where media fetches the JWKS and introspects raw API keys.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// CoreServiceURL is where media resolves a device key to its vehicle and
// checks organization membership.
var CoreServiceURL = os.Getenv("CORE_SERVICE_URL")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

// S3Bucket holds every video object. Clients never get credentials for it:
// media presigns each upload and download.
var S3Bucket = os.Getenv("MEDIA_S3_BUCKET")
var S3Region = os.Getenv("MEDIA_S3_REGION")

// S3Endpoint is set only for S3-compatible storage such as the local
// SeaweedFS; empty means AWS. S3PublicEndpoint is the address clients reach
// the same storage on, when it differs from the one media uses.
var S3Endpoint = os.Getenv("MEDIA_S3_ENDPOINT")
var S3PublicEndpoint = os.Getenv("MEDIA_S3_PUBLIC_ENDPOINT")

// Static credentials; when both are empty the AWS default chain is used.
var S3AccessKeyID = os.Getenv("MEDIA_S3_ACCESS_KEY_ID")
var S3SecretAccessKey = os.Getenv("MEDIA_S3_SECRET_ACCESS_KEY")

// LiveKit carries real-time video. LiveKitURL is the address clients connect
// to; media only signs their tokens and never talks to LiveKit itself. Live
// video is off when all three are empty.
var LiveKitURL = os.Getenv("LIVEKIT_URL")
var LiveKitAPIKey = os.Getenv("LIVEKIT_API_KEY")
var LiveKitAPISecret = os.Getenv("LIVEKIT_API_SECRET")

func LiveEnabled() bool {
	return LiveKitURL != ""
}

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 26

var CacheTTL = 30 * time.Second

// VideoIdleTimeout is how long a video can go without its device touching it
// before media ends it at its last uploaded segment, or deletes it if nothing
// was ever uploaded. VideoSweepInterval is how often media looks for them.
var VideoIdleTimeout = 48 * time.Hour
var VideoSweepInterval = time.Hour

const (
	UploadURLExpiry   = 15 * time.Minute
	PlaybackURLExpiry = 6 * time.Hour

	MaxInitBytes       = 1 << 20
	MaxSegmentBytes    = 64 << 20
	MaxSegmentDuration = time.Minute
	MaxSegmentSeq      = 1_000_000
	MaxVideosPerPage   = 100

	LiveTokenTTL = time.Hour
)

func IsProduction() bool {
	return Env == "PROD"
}
