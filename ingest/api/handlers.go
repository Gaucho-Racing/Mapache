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
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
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
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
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
		if uploader != nil {
			recorder.Record(service.Event{Uploader: uploader, Transport: service.TransportHTTP, Refused: true,
				Problem: &service.Problem{Kind: service.ProblemCredential, Message: err.Error()}})
		}
		failCredential(c, err)
		return
	}

	ev := service.Event{Uploader: uploader, Transport: service.TransportHTTP}
	refuse := func(status int, kind, message string) {
		ev.Refused = true
		ev.Problem = &service.Problem{Kind: kind, Message: message}
		fail(c, status, message)
	}
	body := &countingReader{ReadCloser: c.Request.Body}
	defer func() {
		ev.Bytes = int(body.n)
		recorder.Record(ev)
	}()

	release, err := limiter.Begin(c.Request.Context(), uploader)
	if err != nil {
		refuse(limitFailure(c, err))
		return
	}
	defer release()

	if mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || mediaType != "application/json" {
		refuse(http.StatusUnsupportedMediaType, service.ProblemMalformed, "Content-Type must be application/json")
		return
	}
	decoded, err := decompress(http.MaxBytesReader(c.Writer, body, config.MaxBodyBytes), c.GetHeader("Content-Encoding"))
	if errors.Is(err, errUnsupportedEncoding) {
		refuse(http.StatusUnsupportedMediaType, service.ProblemMalformed, err.Error())
		return
	}
	if err != nil {
		refuse(decodeFailure(err))
		return
	}
	defer decoded.Close()

	batch, result, err := service.Decode(&limitedReader{r: decoded, n: config.MaxDecodedBytes}, config.MaxSignalsPerUpload, time.Now())
	if err != nil {
		refuse(decodeFailure(err))
		return
	}
	if err := limiter.TakeSignals(c.Request.Context(), uploader, batch.Len()); err != nil {
		ev.Rejected = batch.Len() + result.Rejected
		refuse(limitFailure(c, err))
		return
	}

	result.UploadID = service.NewUploadID()
	if err := service.Insert(c.Request.Context(), database.CH, uploader, result.UploadID, batch, config.InsertBlockSize); err != nil {
		slog.Error("insert signals", "upload_id", result.UploadID, "vehicle_id", uploader.VehicleID, "error", err)
		c.Header("Retry-After", "5")
		ev.Rejected = batch.Len() + result.Rejected
		refuse(http.StatusServiceUnavailable, service.ProblemUnavailable, "could not store signals; retry the upload")
		return
	}
	ev.Accepted, ev.Rejected = result.Accepted, result.Rejected
	if result.Rejected > 0 {
		ev.Problem = &service.Problem{Kind: service.ProblemInvalidSignals, UploadID: result.UploadID, Errors: result.Errors,
			Message: strconv.Itoa(result.Rejected) + " of " + strconv.Itoa(result.Accepted+result.Rejected) + " signals were rejected"}
	}
	c.JSON(http.StatusOK, result)
}

func UploadFrames(c *gin.Context) {
	bearer, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(bearer) == "" {
		fail(c, http.StatusUnauthorized, "an api key or access token is required")
		return
	}
	uploader, err := resolver.Resolve(c.Request.Context(), strings.TrimSpace(bearer))
	if err != nil {
		if uploader != nil {
			recorder.Record(service.Event{Uploader: uploader, Transport: service.TransportHTTP, Refused: true,
				Problem: &service.Problem{Kind: service.ProblemCredential, Message: err.Error()}})
		}
		failCredential(c, err)
		return
	}

	ev := service.Event{Uploader: uploader, Transport: service.TransportHTTP}
	refuse := func(status int, kind, message string) {
		ev.Refused = true
		ev.Problem = &service.Problem{Kind: kind, Message: message}
		fail(c, status, message)
	}
	body := &countingReader{ReadCloser: c.Request.Body}
	defer func() {
		ev.Bytes = int(body.n)
		recorder.Record(ev)
	}()

	release, err := limiter.Begin(c.Request.Context(), uploader)
	if err != nil {
		refuse(limitFailure(c, err))
		return
	}
	defer release()

	var format service.FrameFormat
	switch mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type")); mediaType {
	case "application/json":
		format = service.FramesJSON
	case "application/octet-stream":
		format = service.FramesBinary
	default:
		refuse(http.StatusUnsupportedMediaType, service.ProblemMalformed, "Content-Type must be application/json or application/octet-stream")
		return
	}
	decoded, err := decompress(http.MaxBytesReader(c.Writer, body, config.MaxBodyBytes), c.GetHeader("Content-Encoding"))
	if errors.Is(err, errUnsupportedEncoding) {
		refuse(http.StatusUnsupportedMediaType, service.ProblemMalformed, err.Error())
		return
	}
	if err != nil {
		refuse(frameDecodeFailure(err))
		return
	}
	defer decoded.Close()
	payload, err := io.ReadAll(&limitedReader{r: decoded, n: config.MaxDecodedBytes})
	if err != nil {
		refuse(frameDecodeFailure(err))
		return
	}

	frames, result, err := service.DecodeFrames(payload, format, config.MaxFramesPerUpload, time.Now())
	if err != nil {
		refuse(frameDecodeFailure(err))
		return
	}
	timeline, err := schemas.Timeline(c.Request.Context(), uploader.OrgID, uploader.VehicleID)
	if err != nil {
		slog.Error("load can schemas", "vehicle_id", uploader.VehicleID, "error", err)
		c.Header("Retry-After", "5")
		ev.Rejected = frames.Len() + result.Rejected
		refuse(http.StatusServiceUnavailable, service.ProblemUnavailable, "could not load the vehicle's CAN Database; retry the upload")
		return
	}
	batch, undecoded := service.DecodeSignals(frames, timeline)
	if err := limiter.TakeSignals(c.Request.Context(), uploader, batch.Len()); err != nil {
		ev.Rejected = frames.Len() + result.Rejected
		refuse(limitFailure(c, err))
		return
	}

	result.UploadID = service.NewUploadID()
	part := service.Part{Uploader: uploader, UploadID: result.UploadID, Batch: batch, Frames: frames}
	if err := service.InsertParts(c.Request.Context(), database.CH, []service.Part{part}, config.InsertBlockSize); err != nil {
		slog.Error("insert can frames", "upload_id", result.UploadID, "vehicle_id", uploader.VehicleID, "error", err)
		c.Header("Retry-After", "5")
		ev.Rejected = frames.Len() + result.Rejected
		refuse(http.StatusServiceUnavailable, service.ProblemUnavailable, "could not store frames; retry the upload")
		return
	}
	result.Signals, result.Undecoded = batch.Len(), undecoded
	ev.Accepted, ev.Rejected = batch.Len(), result.Rejected
	if result.Rejected > 0 {
		ev.Problem = &service.Problem{Kind: service.ProblemInvalidFrames, UploadID: result.UploadID, Errors: result.Errors,
			Message: strconv.Itoa(result.Rejected) + " of " + strconv.Itoa(result.Accepted+result.Rejected) + " frames were rejected"}
	}
	c.JSON(http.StatusOK, result)
}

func frameDecodeFailure(err error) (status int, kind, message string) {
	if errors.Is(err, service.ErrTooManyFrames) {
		return http.StatusRequestEntityTooLarge, service.ProblemTooLarge, "an upload holds at most " + strconv.Itoa(config.MaxFramesPerUpload) + " frames; split it into smaller uploads"
	}
	return decodeFailure(err)
}

type countingReader struct {
	io.ReadCloser
	n int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	r.n += int64(n)
	return n, err
}

type kafkaTopics struct {
	SignalsTopic string `json:"signals_topic"`
	ErrorsTopic  string `json:"errors_topic"`
	GroupPrefix  string `json:"group_prefix"`
}

// ProvisionKafkaKey creates a key's topics and ACLs. Core calls it when Kafka
// is turned on for a connection, and again for the new key when one replaces it.
func ProvisionKafkaKey(c *gin.Context) {
	keyID, ok := kafkaKeyID(c)
	if !ok {
		return
	}
	if err := kafka.Provision(c.Request.Context(), keyID); err != nil {
		slog.Error("provision kafka topics", "key_id", keyID, "error", err)
		fail(c, http.StatusServiceUnavailable, "could not create kafka topics; retry")
		return
	}
	c.JSON(http.StatusOK, kafkaTopics{
		SignalsTopic: kafkaingest.SignalsTopic(keyID),
		ErrorsTopic:  kafkaingest.ErrorsTopic(keyID),
		GroupPrefix:  keyID,
	})
}

// RevokeKafkaAccess deletes a key's ACLs but keeps its topics. Core calls it
// when Kafka is turned off for a connection.
func RevokeKafkaAccess(c *gin.Context) {
	keyID, ok := kafkaKeyID(c)
	if !ok {
		return
	}
	if err := kafka.RevokeAccess(c.Request.Context(), keyID); err != nil {
		slog.Error("revoke kafka access", "key_id", keyID, "error", err)
		fail(c, http.StatusServiceUnavailable, "could not revoke kafka access; retry")
		return
	}
	c.Status(http.StatusNoContent)
}

// DeprovisionKafkaKey deletes a retired key's ACLs and topics. Core calls it
// when the key is replaced, the device is disconnected or the org is deleted.
func DeprovisionKafkaKey(c *gin.Context) {
	keyID, ok := kafkaKeyID(c)
	if !ok {
		return
	}
	if err := kafka.Deprovision(c.Request.Context(), keyID); err != nil {
		slog.Error("deprovision kafka topics", "key_id", keyID, "error", err)
		fail(c, http.StatusServiceUnavailable, "could not delete kafka topics; retry")
		return
	}
	c.Status(http.StatusNoContent)
}

func kafkaKeyID(c *gin.Context) (string, bool) {
	if kafka == nil {
		fail(c, http.StatusNotFound, "kafka ingest is not enabled")
		return "", false
	}
	keyID := c.Param("key")
	if !kafkaingest.ValidKeyID(keyID) {
		fail(c, http.StatusBadRequest, "key must be an api key id")
		return "", false
	}
	return keyID, true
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

// limitFailure sets Retry-After and says how to answer a refused upload.
func limitFailure(c *gin.Context, err error) (status int, kind, message string) {
	var limit *service.LimitError
	switch {
	case errors.As(err, &limit):
		c.Header("Retry-After", strconv.Itoa(max(limit.RetryAfterSeconds(), 1)))
		if limit.Busy {
			return http.StatusServiceUnavailable, service.ProblemUnavailable, limit.Message
		}
		return http.StatusTooManyRequests, service.ProblemRateLimited, limit.Message
	case errors.Is(err, service.ErrSignalsOverBurst):
		return http.StatusRequestEntityTooLarge, service.ProblemTooLarge, err.Error()
	}
	slog.Error("rate limit", "error", err)
	return http.StatusInternalServerError, service.ProblemUnavailable, "internal server error"
}

func decodeFailure(err error) (status int, kind, message string) {
	var bad *service.BadRequestError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &bad):
		return http.StatusBadRequest, service.ProblemMalformed, bad.Message
	case errors.As(err, &tooLarge), errors.Is(err, errDecodedTooLarge):
		return http.StatusRequestEntityTooLarge, service.ProblemTooLarge, "the body is larger than ingest accepts; split it into smaller uploads"
	case errors.Is(err, service.ErrTooManySignals):
		return http.StatusRequestEntityTooLarge, service.ProblemTooLarge, "an upload holds at most " + strconv.Itoa(config.MaxSignalsPerUpload) + " signals; split it into smaller uploads"
	}
	return http.StatusBadRequest, service.ProblemMalformed, "could not read the request body; check that it matches its Content-Encoding"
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
	auth, err := service.AuthenticateMQTT(c.Request.Context(), resolver, req.Username, req.Password, req.ClientID)
	if err != nil {
		slog.Error("authenticate mqtt client", "username", req.Username, "error", err)
		fail(c, http.StatusServiceUnavailable, service.ErrUnavailable.Error())
		return
	}
	c.JSON(http.StatusOK, auth)
}
