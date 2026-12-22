package api

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	kafkaingest "github.com/gaucho-racing/mapache/ingest/kafka"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
)

// Ping doubles as the readiness probe: it fails until ClickHouse is reachable
// and has the migrations this build needs.
func Ping(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	version, err := database.SchemaVersion(ctx)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "clickhouse is unreachable: " + err.Error()})
		return
	}
	if version < config.ClickHouseSchemaVersion {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "clickhouse schema is at version " + strconv.FormatInt(version, 10) +
			", ingest requires " + strconv.Itoa(config.ClickHouseSchemaVersion) + "; run the pending migrations"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!"})
}

var (
	errDecodedTooLarge     = errors.New("decompressed body is too large")
	errUnsupportedEncoding = errors.New("Content-Encoding must be gzip, zstd or identity")
)

func UploadSignals(c *gin.Context) {
	bearer, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(bearer) == "" {
		fail(c, http.StatusUnauthorized, "an api key or access token is required")
		return
	}
	uploader, err := resolver.Resolve(c.Request.Context(), strings.TrimSpace(bearer))
	if err != nil {
		failCredential(c, err)
		return
	}

	release, err := limiter.Begin(c.Request.Context(), uploader)
	if err != nil {
		failLimit(c, err)
		return
	}
	defer release()

	if mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || mediaType != "application/json" {
		fail(c, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	body, err := decompress(http.MaxBytesReader(c.Writer, c.Request.Body, config.MaxBodyBytes), c.GetHeader("Content-Encoding"))
	if errors.Is(err, errUnsupportedEncoding) {
		fail(c, http.StatusUnsupportedMediaType, err.Error())
		return
	}
	if err != nil {
		failDecode(c, err)
		return
	}
	defer body.Close()

	batch, result, err := service.Decode(&limitedReader{r: body, n: config.MaxDecodedBytes}, config.MaxSignalsPerUpload, time.Now())
	if err != nil {
		failDecode(c, err)
		return
	}
	if err := limiter.TakeSignals(c.Request.Context(), uploader, batch.Len()); err != nil {
		failLimit(c, err)
		return
	}

	result.UploadID = service.NewUploadID()
	if err := service.Insert(c.Request.Context(), database.CH, uploader, result.UploadID, batch, config.InsertBlockSize); err != nil {
		slog.Error("insert signals", "upload_id", result.UploadID, "vehicle_id", uploader.VehicleID, "error", err)
		c.Header("Retry-After", "5")
		fail(c, http.StatusServiceUnavailable, "could not store signals; retry the upload")
		return
	}
	c.JSON(http.StatusOK, result)
}

type kafkaTopics struct {
	SignalsTopic string `json:"signals_topic"`
	ErrorsTopic  string `json:"errors_topic"`
	GroupPrefix  string `json:"group_prefix"`
}

// ProvisionKafka creates the calling key's topics and ACLs, so it can then
// produce with an access token over SASL OAUTHBEARER. Calling it again is harmless.
func ProvisionKafka(c *gin.Context) {
	if kafka == nil {
		fail(c, http.StatusNotFound, "kafka ingest is not enabled")
		return
	}
	bearer, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(bearer) == "" {
		fail(c, http.StatusUnauthorized, "an api key or access token is required")
		return
	}
	uploader, err := resolver.Resolve(c.Request.Context(), strings.TrimSpace(bearer))
	if err != nil {
		failCredential(c, err)
		return
	}
	if err := kafka.Provision(c.Request.Context(), uploader.KeyID); err != nil {
		slog.Error("provision kafka topics", "key_id", uploader.KeyID, "error", err)
		c.Header("Retry-After", "5")
		fail(c, http.StatusServiceUnavailable, "could not provision kafka topics; retry")
		return
	}
	c.JSON(http.StatusOK, kafkaTopics{
		SignalsTopic: kafkaingest.SignalsTopic(uploader.KeyID),
		ErrorsTopic:  kafkaingest.ErrorsTopic(uploader.KeyID),
		GroupPrefix:  uploader.KeyID,
	})
}

func decompress(r io.ReadCloser, encoding string) (io.ReadCloser, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return r, nil
	case "gzip":
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, &service.BadRequestError{Message: "body is not valid gzip"}
		}
		return gz, nil
	case "zstd":
		zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(config.MaxDecodedBytes))
		if err != nil {
			return nil, &service.BadRequestError{Message: "body is not valid zstd"}
		}
		return zr.IOReadCloser(), nil
	}
	return nil, errUnsupportedEncoding
}

// limitedReader fails instead of truncating, so a decompression bomb surfaces
// as an error rather than as a cut-off body that looks like bad JSON.
type limitedReader struct {
	r io.Reader
	n int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, errDecodedTooLarge
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}

func failCredential(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidCredential), errors.Is(err, service.ErrNotConnected), errors.Is(err, service.ErrKeyRevoked):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrDevicesOnly), errors.Is(err, service.ErrDisabled):
		fail(c, http.StatusForbidden, err.Error())
	case errors.Is(err, service.ErrArchived):
		fail(c, http.StatusConflict, err.Error())
	default:
		slog.Error("resolve credential", "error", err)
		c.Header("Retry-After", "5")
		fail(c, http.StatusServiceUnavailable, service.ErrUnavailable.Error())
	}
}

func failLimit(c *gin.Context, err error) {
	var limit *service.LimitError
	switch {
	case errors.As(err, &limit):
		c.Header("Retry-After", strconv.Itoa(max(limit.RetryAfterSeconds(), 1)))
		status := http.StatusTooManyRequests
		if limit.Busy {
			status = http.StatusServiceUnavailable
		}
		fail(c, status, limit.Message)
	case errors.Is(err, service.ErrSignalsOverBurst):
		fail(c, http.StatusRequestEntityTooLarge, err.Error())
	default:
		slog.Error("rate limit", "error", err)
		fail(c, http.StatusInternalServerError, "internal server error")
	}
}

func failDecode(c *gin.Context, err error) {
	var bad *service.BadRequestError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &bad):
		fail(c, http.StatusBadRequest, bad.Message)
	case errors.As(err, &tooLarge), errors.Is(err, errDecodedTooLarge):
		fail(c, http.StatusRequestEntityTooLarge, "the body is larger than ingest accepts; split it into smaller uploads")
	case errors.Is(err, service.ErrTooManySignals):
		fail(c, http.StatusRequestEntityTooLarge, "an upload holds at most "+strconv.Itoa(config.MaxSignalsPerUpload)+" signals; split it into smaller uploads")
	default:
		fail(c, http.StatusBadRequest, "could not read the request body; check that it matches its Content-Encoding")
	}
}

type mqttAuthRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	ClientID string `json:"clientid"`
}

// MQTTAuth answers EMQX's HTTP authentication hook. A 503 makes EMQX treat
// the hook as ignored, and with no other authenticator the client is refused.
func MQTTAuth(c *gin.Context) {
	var req mqttAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, service.MQTTAuth{Result: "deny"})
		return
	}
	auth, err := resolver.AuthenticateMQTT(c.Request.Context(), req.Username, req.Password, req.ClientID)
	if err != nil {
		slog.Error("authenticate mqtt client", "username", req.Username, "error", err)
		fail(c, http.StatusServiceUnavailable, service.ErrUnavailable.Error())
		return
	}
	c.JSON(http.StatusOK, auth)
}
