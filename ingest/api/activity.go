package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gin-gonic/gin"
)

func GetActivity(c *gin.Context) {
	if !requireMember(c) {
		return
	}
	rng, ok := service.ParseRange(c.DefaultQuery("range", "24h"), time.Now())
	if !ok {
		fail(c, http.StatusBadRequest, "range must be 1h, 6h, 24h or 7d")
		return
	}
	activity, err := service.ReadActivity(c.Request.Context(), database.CH, c.Param("org"), c.Query("device_id"), rng)
	if err != nil {
		slog.Error("read ingest activity", "org_id", c.Param("org"), "error", err)
		fail(c, http.StatusServiceUnavailable, "could not read ingest activity; retry")
		return
	}
	c.JSON(http.StatusOK, activity)
}

func GetVehicleSummary(c *gin.Context) {
	if !requireMember(c) {
		return
	}
	summary, err := service.ReadVehicleSummary(c.Request.Context(), database.CH, c.Param("org"), c.Param("vehicle"), time.Now())
	if err != nil {
		slog.Error("read vehicle summary", "org_id", c.Param("org"), "vehicle_id", c.Param("vehicle"), "error", err)
		fail(c, http.StatusServiceUnavailable, "could not read the vehicle summary; retry")
		return
	}
	c.JSON(http.StatusOK, summary)
}

func ListProblems(c *gin.Context) {
	if !requireMember(c) {
		return
	}
	rng, ok := service.ParseRange(c.DefaultQuery("range", "24h"), time.Now())
	if !ok {
		fail(c, http.StatusBadRequest, "range must be 1h, 6h, 24h or 7d")
		return
	}
	filter := service.ProblemFilter{
		From:      rng.From,
		VehicleID: c.Query("vehicle_id"),
		DeviceID:  c.Query("device_id"),
		Transport: c.Query("transport"),
		Limit:     50,
	}
	if v := c.Query("limit"); v != "" {
		limit, err := strconv.Atoi(v)
		if err != nil || limit < 1 || limit > config.MaxProblemsPerPage {
			fail(c, http.StatusBadRequest, "limit must be between 1 and "+strconv.Itoa(config.MaxProblemsPerPage))
			return
		}
		filter.Limit = limit
	}
	if v := c.Query("before"); v != "" {
		before, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			fail(c, http.StatusBadRequest, "before must be an RFC 3339 timestamp")
			return
		}
		filter.Before = &before
	}
	problems, err := service.ReadProblems(c.Request.Context(), database.CH, c.Param("org"), filter)
	if err != nil {
		slog.Error("read ingest problems", "org_id", c.Param("org"), "error", err)
		fail(c, http.StatusServiceUnavailable, "could not read ingest problems; retry")
		return
	}
	c.JSON(http.StatusOK, problems)
}

func requireMember(c *gin.Context) bool {
	bearer, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(bearer) == "" {
		fail(c, http.StatusUnauthorized, "an access token is required")
		return false
	}
	_, err := resolver.RequireMember(c.Request.Context(), strings.TrimSpace(bearer), c.Param("org"))
	switch {
	case err == nil:
		return true
	case errors.Is(err, service.ErrInvalidCredential):
		fail(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, service.ErrMembersOnly), errors.Is(err, authtoken.ErrEmailUnverified):
		fail(c, http.StatusForbidden, err.Error())
	case errors.Is(err, service.ErrNotMember):
		fail(c, http.StatusNotFound, err.Error())
	default:
		slog.Error("check membership", "error", err)
		c.Header("Retry-After", "5")
		fail(c, http.StatusServiceUnavailable, service.ErrUnavailable.Error())
	}
	return false
}
