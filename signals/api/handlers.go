package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
	pkgjobs "github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"github.com/gaucho-racing/mapache/signals/config"
	"github.com/gaucho-racing/mapache/signals/database"
	"github.com/gaucho-racing/mapache/signals/service"
	"github.com/gin-gonic/gin"
)

func Ping(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	sqlDB, err := database.DB.DB()
	if err == nil {
		err = dbversion.Require(ctx, sqlDB, config.SchemaVersion)
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
		return
	}
	version, err := database.ClickHouseSchemaVersion(ctx)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "clickhouse is unreachable: " + err.Error()})
		return
	}
	if version < config.ClickHouseSchemaVersion {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "clickhouse schema is at version " + strconv.FormatInt(version, 10) +
			", signals requires " + strconv.Itoa(config.ClickHouseSchemaVersion) + "; run the pending migrations"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}

func ListSignals(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	signals, err := service.ListSignals(c.Request.Context(), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, signals, err)
}

func ReadSeries(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	readSeries(c, config.MaxPoints)
}

func ListUniversal(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	if _, ok := requireVehicle(c, false); !ok {
		return
	}
	views, err := service.ListUniversal(c.Request.Context(), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, views, err)
}

func SetMapping(c *gin.Context) {
	m, ok := requireManager(c)
	if !ok {
		return
	}
	var in service.MappingInput
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	view, err := service.SetMapping(c.Request.Context(), c.Param("org"), c.Param("vehicle"), c.Param("name"), m.EntityID, in)
	if err == nil {
		redetect(c, c.Param("name"))
	}
	respond(c, http.StatusOK, view, err)
}

func ResetMapping(c *gin.Context) {
	if _, ok := requireManager(c); !ok {
		return
	}
	view, err := service.ResetMapping(c.Request.Context(), c.Param("org"), c.Param("vehicle"), c.Param("name"))
	if err == nil {
		redetect(c, c.Param("name"))
	}
	respond(c, http.StatusOK, view, err)
}

func InternalExtent(c *gin.Context) {
	extent, err := service.ReadExtent(c.Request.Context(), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, extent, err)
}

func InternalSeries(c *gin.Context) {
	readSeries(c, config.MaxInternalPoints)
}

func InternalActivity(c *gin.Context) {
	w, ok := window(c, config.MaxInternalPoints)
	if !ok {
		return
	}
	buckets, err := service.ReadActivity(c.Request.Context(), c.Param("org"), c.Param("vehicle"), w)
	respond(c, http.StatusOK, gin.H{"bucket_ms": w.Bucket.Milliseconds(), "buckets": buckets}, err)
}

func readSeries(c *gin.Context, limit int64) {
	w, ok := window(c, limit)
	if !ok {
		return
	}
	var names []string
	for n := range strings.SplitSeq(c.Query("names"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	series, err := service.ReadSeries(c.Request.Context(), c.Param("org"), c.Param("vehicle"), names, w)
	respond(c, http.StatusOK, gin.H{"bucket_ms": w.Bucket.Milliseconds(), "series": series}, err)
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

func bearer(c *gin.Context) (string, bool) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	return strings.TrimSpace(token), ok && strings.TrimSpace(token) != ""
}

func requireMember(c *gin.Context) (*credential.Member, bool) {
	token, ok := bearer(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "an access token is required")
		return nil, false
	}
	m, err := resolver.RequireAccess(c.Request.Context(), token, c.Param("org"))
	switch {
	case err == nil:
		return m, true
	case errors.Is(err, credential.ErrInvalidCredential):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, credential.ErrMembersOnly):
		fail(c, http.StatusForbidden, "only members of an organization can read its signals")
	case errors.Is(err, authtoken.ErrEmailUnverified):
		fail(c, http.StatusForbidden, err.Error())
	case errors.Is(err, credential.ErrNotMember):
		fail(c, http.StatusNotFound, err.Error())
	default:
		unavailable(c, "check membership", err)
	}
	return nil, false
}

func requireVehicle(c *gin.Context, writable bool) (*credential.Vehicle, bool) {
	v, err := resolver.Vehicle(c.Request.Context(), c.Param("org"), c.Param("vehicle"))
	switch {
	case err == nil && writable && v.ArchivedAt != nil:
		fail(c, http.StatusConflict, service.ErrArchived.Error())
	case err == nil:
		return v, true
	case errors.Is(err, credential.ErrVehicleNotFound):
		fail(c, http.StatusNotFound, err.Error())
	default:
		unavailable(c, "look up vehicle", err)
	}
	return nil, false
}

func requireManager(c *gin.Context) (*credential.Member, bool) {
	m, ok := requireMember(c)
	if !ok {
		return nil, false
	}
	if !m.Can(permission.VehiclesManage) {
		fail(c, http.StatusForbidden, "you need the "+string(permission.VehiclesManage)+" permission to change universal signals")
		return nil, false
	}
	if _, ok := requireVehicle(c, true); !ok {
		return nil, false
	}
	return m, true
}

func respond(c *gin.Context, status int, data any, err error) {
	var invalid *service.ValidationError
	switch {
	case err == nil:
		c.JSON(status, data)
	case errors.As(err, &invalid):
		fail(c, http.StatusBadRequest, invalid.Message)
	case errors.Is(err, service.ErrUnknownUniversal):
		fail(c, http.StatusNotFound, err.Error())
	default:
		unavailable(c, "signals request", err)
	}
}

func unavailable(c *gin.Context, what string, err error) {
	slog.Error(what, "path", c.FullPath(), "error", err)
	c.Header("Retry-After", "5")
	fail(c, http.StatusServiceUnavailable, "signals is unavailable right now; retry later")
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}

// redetect has a vehicle's sessions found again across all of its data when
// a signal detection reads changes source. The mapping is already saved, so
// a failure here is logged rather than refused.
func redetect(c *gin.Context, universal string) {
	if !slices.Contains(service.SessionSignals, universal) {
		return
	}
	p := pkgjobs.InferSessionsPayload{OrgID: c.Param("org"), VehicleID: c.Param("vehicle"), Full: true}
	if _, err := jobs.Enqueue(c.Request.Context(), pkgjobs.InferSessions, p.VehicleID, p); err != nil {
		slog.Error("enqueue session inference", "vehicle_id", p.VehicleID, "error", err)
	}
}
