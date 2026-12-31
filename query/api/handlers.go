package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/query/config"
	"github.com/gaucho-racing/mapache/query/database"
	"github.com/gaucho-racing/mapache/query/service"
	"github.com/gin-gonic/gin"
)

func Ping(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	version, err := database.ClickHouseSchemaVersion(ctx)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "clickhouse is unreachable: " + err.Error()})
		return
	}
	if version < config.ClickHouseSchemaVersion {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "clickhouse schema is at version " + strconv.FormatInt(version, 10) +
			", query requires " + strconv.Itoa(config.ClickHouseSchemaVersion) + "; run the pending migrations"})
		return
	}
	if err := database.Valkey.Do(ctx, database.Valkey.B().Ping().Build()).Error(); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "valkey is unreachable: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}

// Catalog is the language's functions, aggregations and filters, for
// editors to complete and document.
func Catalog(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"functions":   service.Catalog(),
		"aggs":        service.Aggs,
		"filter_keys": service.FilterKeys,
		"fill_modes":  service.FillModes,
		"universal":   service.UniversalNames(),
		"tables": []gin.H{
			{"name": "signals", "doc": "One row per time bucket (resolution, 100ms by default) with ts and a column per signal, averaged."},
			{"name": "readings", "doc": "One row per reading: ts, name, value, device_id, upload_id, can_schema_id."},
		},
	})
}

type metricsRequest struct {
	Queries  []service.Query `json:"queries"`
	From     time.Time       `json:"from"`
	To       time.Time       `json:"to"`
	Interval string          `json:"interval"`
	Points   int             `json:"points"`
}

func Metrics(c *gin.Context) {
	if _, ok := requireVehicleMember(c); !ok {
		return
	}
	var req metricsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "send queries, from and to")
		return
	}
	var interval time.Duration
	if req.Interval != "" {
		var err error
		if interval, err = time.ParseDuration(req.Interval); err != nil {
			fail(c, http.StatusBadRequest, "interval must be a duration such as 100ms")
			return
		}
	}
	resp, err := service.Run(c.Request.Context(), c.Param("org"), c.Param("vehicle"), req.Queries, req.From, req.To, interval, req.Points)
	respond(c, resp, err)
}

func SQL(c *gin.Context) {
	if _, ok := requireVehicleMember(c); !ok {
		return
	}
	var req service.SQLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "send sql, and optionally from, to and resolution")
		return
	}
	resp, err := service.RunSQL(c.Request.Context(), c.Param("org"), c.Param("vehicle"), req)
	respond(c, resp, err)
}

func ListSignals(c *gin.Context) {
	if _, ok := requireVehicleMember(c); !ok {
		return
	}
	signals, err := service.ListSignals(c.Request.Context(), c.Param("org"), c.Param("vehicle"))
	respond(c, signals, err)
}

func ReadSeries(c *gin.Context) {
	if _, ok := requireVehicleMember(c); !ok {
		return
	}
	if w, ok := window(c, config.MaxPoints); ok {
		readSeries(c, w)
	}
}

func InternalExtent(c *gin.Context) {
	extent, err := service.ReadExtent(c.Request.Context(), c.Param("org"), c.Param("vehicle"))
	respond(c, extent, err)
}

func InternalSeries(c *gin.Context) {
	if w, ok := internalWindow(c); ok {
		readSeries(c, w)
	}
}

func internalWindow(c *gin.Context) (service.Window, bool) {
	w, ok := window(c, config.MaxInternalPoints)
	w.Fresh = true
	return w, ok
}

func InternalActivity(c *gin.Context) {
	w, ok := internalWindow(c)
	if !ok {
		return
	}
	buckets, err := service.ReadActivity(c.Request.Context(), c.Param("org"), c.Param("vehicle"), w)
	respond(c, gin.H{"bucket_ms": w.Bucket.Milliseconds(), "buckets": buckets}, err)
}

func readSeries(c *gin.Context, w service.Window) {
	var names []string
	for n := range strings.SplitSeq(c.Query("names"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	series, err := service.ReadSeries(c.Request.Context(), c.Param("org"), c.Param("vehicle"), names, w)
	respond(c, gin.H{"bucket_ms": w.Bucket.Milliseconds(), "series": series}, err)
}

// window reads from and to as RFC 3339 times and bucket as a Go duration.
func window(c *gin.Context, limit int64) (service.Window, bool) {
	w := service.Window{MaxBuckets: limit}
	var err error
	if w.From, err = time.Parse(time.RFC3339Nano, c.Query("from")); err != nil {
		fail(c, http.StatusBadRequest, "from must be an RFC 3339 time")
		return w, false
	}
	if w.To, err = time.Parse(time.RFC3339Nano, c.Query("to")); err != nil {
		fail(c, http.StatusBadRequest, "to must be an RFC 3339 time")
		return w, false
	}
	if w.Bucket, err = time.ParseDuration(c.DefaultQuery("bucket", "1s")); err != nil {
		fail(c, http.StatusBadRequest, "bucket must be a duration such as 500ms or 1m")
		return w, false
	}
	return w, true
}

func respond(c *gin.Context, data any, err error) {
	var invalid *service.ValidationError
	switch {
	case err == nil:
		c.JSON(http.StatusOK, data)
	case errors.As(err, &invalid):
		c.AbortWithStatusJSON(http.StatusBadRequest, invalid)
	case errors.Is(err, context.Canceled):
		c.Status(499)
	default:
		unavailable(c, "query request", err)
	}
}

func bearer(c *gin.Context) (string, bool) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	return strings.TrimSpace(token), ok && strings.TrimSpace(token) != ""
}

func requireVehicleMember(c *gin.Context) (*credential.Member, bool) {
	token, ok := bearer(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "an access token is required")
		return nil, false
	}
	m, status, msg := authorize(c.Request.Context(), token, c.Param("org"), c.Param("vehicle"))
	if status != 0 {
		if status == http.StatusServiceUnavailable {
			c.Header("Retry-After", "5")
		}
		fail(c, status, msg)
		return nil, false
	}
	return m, true
}

// authorize checks that token belongs to a member of org and that vehicle is
// one of its vehicles, returning an HTTP status and message when not.
func authorize(ctx context.Context, token, org, vehicle string) (*credential.Member, int, string) {
	m, err := resolver.RequireAccess(ctx, token, org)
	switch {
	case err == nil:
	case errors.Is(err, credential.ErrInvalidCredential):
		return nil, http.StatusUnauthorized, err.Error()
	case errors.Is(err, credential.ErrMembersOnly):
		return nil, http.StatusForbidden, "only members of an organization can query its signals"
	case errors.Is(err, authtoken.ErrEmailUnverified):
		return nil, http.StatusForbidden, err.Error()
	case errors.Is(err, credential.ErrNotMember):
		return nil, http.StatusNotFound, err.Error()
	default:
		slog.Error("check membership", "error", err)
		return nil, http.StatusServiceUnavailable, "query is unavailable right now; retry later"
	}
	if _, err := resolver.Vehicle(ctx, org, vehicle); err != nil {
		if errors.Is(err, credential.ErrVehicleNotFound) {
			return nil, http.StatusNotFound, err.Error()
		}
		slog.Error("look up vehicle", "error", err)
		return nil, http.StatusServiceUnavailable, "query is unavailable right now; retry later"
	}
	return m, 0, ""
}

func unavailable(c *gin.Context, what string, err error) {
	slog.Error(what, "path", c.FullPath(), "error", err)
	c.Header("Retry-After", "5")
	fail(c, http.StatusServiceUnavailable, "query is unavailable right now; retry later")
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}
