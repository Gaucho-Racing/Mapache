package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/media/config"
	"github.com/gaucho-racing/mapache/media/database"
	"github.com/gaucho-racing/mapache/media/service"
	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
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
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}

func CreateVideo(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	var in service.CreateVideoInput
	if !bind(c, &in) {
		return
	}
	video, err := service.CreateVideo(up, in)
	respond(c, http.StatusCreated, video, err)
}

func RequestInitUpload(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	var in service.InitInput
	if !bind(c, &in) {
		return
	}
	upload, err := service.RequestInitUpload(c.Request.Context(), store, up, c.Param("video"), in)
	respond(c, http.StatusOK, upload, err)
}

func CompleteInitUpload(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	video, err := service.CompleteInitUpload(c.Request.Context(), store, up, c.Param("video"))
	respond(c, http.StatusOK, video, err)
}

func RequestSegmentUpload(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	seq, ok := segmentNumber(c)
	if !ok {
		return
	}
	var in service.SegmentInput
	if !bind(c, &in) {
		return
	}
	upload, err := service.RequestSegmentUpload(c.Request.Context(), store, up, c.Param("video"), seq, in)
	respond(c, http.StatusOK, upload, err)
}

func CompleteSegmentUpload(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	seq, ok := segmentNumber(c)
	if !ok {
		return
	}
	segment, err := service.CompleteSegmentUpload(c.Request.Context(), store, up, c.Param("video"), seq)
	respond(c, http.StatusOK, segment, err)
}

func FinishVideo(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	var in service.FinishInput
	if !bind(c, &in) {
		return
	}
	video, err := service.FinishVideo(up, c.Param("video"), in)
	respond(c, http.StatusOK, video, err)
}

func PublishLive(c *gin.Context) {
	up, ok := requireDevice(c)
	if !ok {
		return
	}
	token, err := service.PublishToken(up)
	respond(c, http.StatusOK, token, err)
}

func WatchLive(c *gin.Context) {
	entityID, ok := requireMember(c)
	if !ok {
		return
	}
	token, err := service.WatchToken(entityID, c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, token, err)
}

func ListVideos(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	var f service.VideoFilter
	for _, p := range []struct {
		name string
		into **time.Time
	}{{"before", &f.Before}, {"from", &f.From}, {"to", &f.To}} {
		if v := c.Query(p.name); v != "" {
			t, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				fail(c, http.StatusBadRequest, p.name+" must be an RFC 3339 time")
				return
			}
			*p.into = &t
		}
	}
	f.Limit, _ = strconv.Atoi(c.Query("limit"))
	videos, err := service.ListVideos(c.Param("org"), c.Param("vehicle"), f)
	respond(c, http.StatusOK, videos, err)
}

func GetVideo(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	video, err := service.GetVideo(c.Param("org"), c.Param("video"))
	respond(c, http.StatusOK, video, err)
}

func GetPlaylist(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	playlist, err := service.Playlist(c.Request.Context(), store, c.Param("org"), c.Param("video"))
	servePlaylist(c, playlist, err)
}

func GetVariantPlaylist(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	name, ok := strings.CutSuffix(c.Param("playlist"), ".m3u8")
	if !ok {
		fail(c, http.StatusNotFound, "rendition not found")
		return
	}
	playlist, err := service.VariantPlaylist(c.Request.Context(), store, c.Param("org"), c.Param("video"), name)
	servePlaylist(c, playlist, err)
}

func servePlaylist(c *gin.Context, playlist string, err error) {
	if err != nil {
		respond(c, http.StatusOK, nil, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/vnd.apple.mpegurl", []byte(playlist))
}

func segmentNumber(c *gin.Context) (int, bool) {
	seq, err := strconv.Atoi(c.Param("seq"))
	if err != nil || seq < 0 {
		fail(c, http.StatusBadRequest, "segment number must be a non-negative integer")
		return 0, false
	}
	return seq, true
}

func bearer(c *gin.Context) (string, bool) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	token = strings.TrimSpace(token)
	return token, ok && token != ""
}

// requireDevice resolves a device's raw key or access token to the vehicle
// its key uploads for.
func requireDevice(c *gin.Context) (*credential.Uploader, bool) {
	token, ok := bearer(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "an api key or access token is required")
		return nil, false
	}
	up, err := resolver.Resolve(c.Request.Context(), token)
	switch {
	case err == nil:
		return up, true
	case errors.Is(err, credential.ErrInvalidCredential), errors.Is(err, credential.ErrNotConnected), errors.Is(err, credential.ErrKeyRevoked):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, credential.ErrDevicesOnly):
		fail(c, http.StatusForbidden, "only devices can upload video")
	case errors.Is(err, credential.ErrDisabled):
		fail(c, http.StatusForbidden, err.Error())
	case errors.Is(err, credential.ErrArchived):
		fail(c, http.StatusConflict, err.Error())
	default:
		unavailable(c, "resolve credential", err)
	}
	return nil, false
}

func requireMember(c *gin.Context) (string, bool) {
	token, ok := bearer(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "an access token is required")
		return "", false
	}
	entityID, err := resolver.RequireMember(c.Request.Context(), token, c.Param("org"))
	switch {
	case err == nil:
		return entityID, true
	case errors.Is(err, credential.ErrInvalidCredential):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, credential.ErrMembersOnly):
		fail(c, http.StatusForbidden, "only members of an organization can watch its video")
	case errors.Is(err, authtoken.ErrEmailUnverified):
		fail(c, http.StatusForbidden, err.Error())
	case errors.Is(err, credential.ErrNotMember):
		fail(c, http.StatusNotFound, err.Error())
	default:
		unavailable(c, "check membership", err)
	}
	return "", false
}

func respond(c *gin.Context, status int, data any, err error) {
	var invalid *service.ValidationError
	var conflict *service.ConflictError
	switch {
	case err == nil:
		c.JSON(status, data)
	case errors.As(err, &invalid):
		fail(c, http.StatusBadRequest, invalid.Message)
	case errors.As(err, &conflict):
		fail(c, http.StatusConflict, conflict.Message)
	case errors.Is(err, service.ErrVideoNotFound), errors.Is(err, service.ErrSegmentNotFound),
		errors.Is(err, service.ErrRenditionNotFound):
		fail(c, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrLiveDisabled):
		fail(c, http.StatusNotImplemented, err.Error())
	default:
		unavailable(c, "media request", err)
	}
}

func unavailable(c *gin.Context, what string, err error) {
	slog.Error(what, "path", c.FullPath(), "error", err)
	c.Header("Retry-After", "5")
	fail(c, http.StatusServiceUnavailable, "media is unavailable right now; retry later")
}

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}
