package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"github.com/gaucho-racing/mapache/sessions/config"
	"github.com/gaucho-racing/mapache/sessions/service"
	"github.com/gin-gonic/gin"
)

func ListSessions(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	f := service.ListFilter{Limit: 50, Dismissed: c.Query("dismissed") == "true"}
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > config.MaxSessionsPerPage {
			fail(c, http.StatusBadRequest, "limit must be between 1 and "+strconv.Itoa(config.MaxSessionsPerPage))
			return
		}
		f.Limit = n
	}
	if v := c.Query("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			fail(c, http.StatusBadRequest, "before must be an RFC 3339 time")
			return
		}
		f.Before = &t
	}
	sessions, err := service.ListSessions(c.Request.Context(), deps.DB, c.Param("org"), c.Param("vehicle"), f)
	respond(c, http.StatusOK, sessions, err)
}

func CreateSession(c *gin.Context) {
	m, ok := requireManager(c, c.Param("vehicle"))
	if !ok {
		return
	}
	var in service.SessionInput
	if !bind(c, &in) {
		return
	}
	s, err := deps.CreateSession(c.Request.Context(), c.Param("org"), c.Param("vehicle"), m.EntityID, in)
	respond(c, http.StatusCreated, s, err)
}

func GetSettings(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	s, err := service.GetSettings(c.Request.Context(), deps.DB, c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, s, err)
}

func SaveSettings(c *gin.Context) {
	m, ok := requireManager(c, c.Param("vehicle"))
	if !ok {
		return
	}
	var in service.SettingsInput
	if !bind(c, &in) {
		return
	}
	s, err := deps.SaveSettings(c.Request.Context(), c.Param("org"), c.Param("vehicle"), m.EntityID, in)
	respond(c, http.StatusOK, s, err)
}

func GetSession(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	s, err := service.GetSession(c.Request.Context(), deps.DB, c.Param("org"), c.Param("session"))
	respond(c, http.StatusOK, s, err)
}

func GetNeighbors(c *gin.Context) {
	if _, ok := requireMember(c); !ok {
		return
	}
	n, err := service.SessionNeighbors(c.Request.Context(), deps.DB, c.Param("org"), c.Param("session"))
	respond(c, http.StatusOK, n, err)
}

func UpdateSession(c *gin.Context) {
	m, ok := requireSessionManager(c)
	if !ok {
		return
	}
	var in service.SessionInput
	if !bind(c, &in) {
		return
	}
	s, err := deps.UpdateSession(c.Request.Context(), c.Param("org"), c.Param("session"), m.EntityID, in)
	respond(c, http.StatusOK, s, err)
}

func SplitSession(c *gin.Context) {
	m, ok := requireSessionManager(c)
	if !ok {
		return
	}
	var in struct {
		At *time.Time `json:"at"`
	}
	if !bind(c, &in) {
		return
	}
	if in.At == nil {
		fail(c, http.StatusBadRequest, "at is required")
		return
	}
	s, err := deps.SplitSession(c.Request.Context(), c.Param("org"), c.Param("session"), m.EntityID, *in.At)
	respond(c, http.StatusOK, s, err)
}

func MergeSessions(c *gin.Context) {
	m, ok := requireSessionManager(c)
	if !ok {
		return
	}
	var in struct {
		SessionID string `json:"session_id"`
	}
	if !bind(c, &in) {
		return
	}
	s, err := deps.MergeSessions(c.Request.Context(), c.Param("org"), c.Param("session"), in.SessionID, m.EntityID)
	respond(c, http.StatusOK, s, err)
}

func DismissSession(c *gin.Context) {
	m, ok := requireSessionManager(c)
	if !ok {
		return
	}
	err := deps.DismissSession(c.Request.Context(), c.Param("org"), c.Param("session"), m.EntityID)
	if err == nil {
		c.Status(http.StatusNoContent)
		return
	}
	respond(c, http.StatusNoContent, nil, err)
}

func ResetSession(c *gin.Context) {
	if _, ok := requireSessionManager(c); !ok {
		return
	}
	s, err := deps.ResetSession(c.Request.Context(), c.Param("org"), c.Param("session"))
	respond(c, http.StatusOK, s, err)
}

func bearer(c *gin.Context) (string, bool) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	token = strings.TrimSpace(token)
	return token, ok && token != ""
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
		fail(c, http.StatusForbidden, "only members of an organization can read its sessions")
	case errors.Is(err, authtoken.ErrEmailUnverified):
		fail(c, http.StatusForbidden, err.Error())
	case errors.Is(err, credential.ErrNotMember):
		fail(c, http.StatusNotFound, err.Error())
	default:
		unavailable(c, "check membership", err)
	}
	return nil, false
}

// requireManager checks sessions.manage and that the vehicle exists in the
// organization and is not archived.
func requireManager(c *gin.Context, vehicleID string) (*credential.Member, bool) {
	m, ok := requireMember(c)
	if !ok {
		return nil, false
	}
	if !m.Can(permission.SessionsManage) {
		fail(c, http.StatusForbidden, "you need the "+string(permission.SessionsManage)+" permission to change sessions")
		return nil, false
	}
	v, err := resolver.Vehicle(c.Request.Context(), c.Param("org"), vehicleID)
	switch {
	case err == nil && v.ArchivedAt != nil:
		fail(c, http.StatusConflict, service.ErrArchived.Error())
	case err == nil:
		return m, true
	case errors.Is(err, credential.ErrVehicleNotFound):
		fail(c, http.StatusNotFound, err.Error())
	default:
		unavailable(c, "look up vehicle", err)
	}
	return nil, false
}

func requireSessionManager(c *gin.Context) (*credential.Member, bool) {
	if _, ok := requireMember(c); !ok {
		return nil, false
	}
	s, err := service.GetSession(c.Request.Context(), deps.DB, c.Param("org"), c.Param("session"))
	if err != nil {
		respond(c, http.StatusOK, nil, err)
		return nil, false
	}
	return requireManager(c, s.VehicleID)
}

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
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
	case errors.Is(err, service.ErrNotFound):
		fail(c, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrDismissed):
		fail(c, http.StatusConflict, err.Error())
	default:
		unavailable(c, "sessions request", err)
	}
}

func unavailable(c *gin.Context, what string, err error) {
	slog.Error(what, "path", c.FullPath(), "error", err)
	c.Header("Retry-After", "5")
	fail(c, http.StatusServiceUnavailable, "sessions is unavailable right now; retry later")
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}
