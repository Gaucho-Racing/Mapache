package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/service"
	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

var verifier *authtoken.Verifier

func Run() {
	verifier = authtoken.NewVerifier(config.AuthServiceURL, config.Issuer)
	router := InitializeRouter()
	InitializeRoutes(router)
	if err := router.Run(":" + config.Port); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}

func InitializeRouter() *gin.Engine {
	if config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowAllOrigins:  true,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Length", "Content-Type", "Authorization"},
		MaxAge:           12 * time.Hour,
		AllowCredentials: true,
	}))
	return r
}

func InitializeRoutes(router *gin.Engine) {
	router.GET(fmt.Sprintf("/%s/ping", config.Service.PathPrefix()), Ping)
	router.GET("/internal/keys/:key/connection", GetKeyConnection)
	router.GET("/internal/orgs/:org/members/:entity", GetMemberAccess)

	core := router.Group("/core", RequireAuth())
	core.GET("/permissions", ListPermissions)

	core.GET("/users/@me", GetMyProfile)
	core.PUT("/users/@me", SaveMyProfile)
	core.GET("/users/:entity", GetUser)

	core.GET("/orgs", ListOrgs)
	core.POST("/orgs", CreateOrg)
	core.GET("/orgs/:org", GetOrg)
	core.PATCH("/orgs/:org", UpdateOrg)
	core.DELETE("/orgs/:org", DeleteOrg)
	core.GET("/orgs/:org/permissions", MyPermissions)

	core.GET("/orgs/:org/roles", ListRoles)
	core.POST("/orgs/:org/roles", CreateRole)
	core.PATCH("/orgs/:org/roles/:role", UpdateRole)
	core.DELETE("/orgs/:org/roles/:role", DeleteRole)

	core.GET("/orgs/:org/members", ListMembers)
	core.PUT("/orgs/:org/members/:entity/roles", SetMemberRoles)
	core.DELETE("/orgs/:org/members/:entity", RemoveMember)

	core.GET("/orgs/:org/vehicles", ListVehicles)
	core.POST("/orgs/:org/vehicles", CreateVehicle)
	core.GET("/orgs/:org/vehicles/:vehicle", GetVehicle)
	core.PATCH("/orgs/:org/vehicles/:vehicle", UpdateVehicle)
	core.POST("/orgs/:org/vehicles/:vehicle/archive", ArchiveVehicle)
	core.POST("/orgs/:org/vehicles/:vehicle/unarchive", UnarchiveVehicle)

	core.GET("/orgs/:org/vehicles/:vehicle/devices", ListVehicleDevices)
	core.DELETE("/orgs/:org/vehicles/:vehicle/devices", DisconnectAllDevices)
	core.PUT("/orgs/:org/vehicles/:vehicle/devices/:device", ConnectDevice)
	core.POST("/orgs/:org/vehicles/:vehicle/devices/:device/key", RotateDeviceKey)
	core.DELETE("/orgs/:org/vehicles/:vehicle/devices/:device", DisconnectDevice)
	core.PUT("/orgs/:org/vehicles/:vehicle/devices/:device/kafka", EnableKafka)
	core.DELETE("/orgs/:org/vehicles/:vehicle/devices/:device/kafka", DisableKafka)

	core.GET("/orgs/:org/devices", ListDevices)
	core.POST("/orgs/:org/devices", CreateDevice)
	core.PATCH("/orgs/:org/devices/:device", UpdateDevice)
	core.POST("/orgs/:org/devices/:device/disable", DisableDevice)
	core.POST("/orgs/:org/devices/:device/enable", EnableDevice)

	core.GET("/orgs/:org/dashboards", ListDashboards)
	core.POST("/orgs/:org/dashboards", CreateDashboard)
	core.GET("/orgs/:org/dashboards/:dashboard", GetDashboard)
	core.PATCH("/orgs/:org/dashboards/:dashboard", RenameDashboard)
	core.GET("/orgs/:org/dashboards/:dashboard/versions", ListDashboardVersions)
	core.POST("/orgs/:org/dashboards/:dashboard/versions", SaveDashboardVersion)
	core.GET("/orgs/:org/dashboards/:dashboard/versions/:version", GetDashboardVersion)
	core.POST("/orgs/:org/dashboards/:dashboard/publish", PublishDashboard)
	core.POST("/orgs/:org/dashboards/:dashboard/archive", ArchiveDashboard)
	core.POST("/orgs/:org/dashboards/:dashboard/unarchive", UnarchiveDashboard)
	core.POST("/orgs/:org/dashboards/:dashboard/share-links", CreateShareLink)
	core.GET("/orgs/:org/share-links/:link", GetShareLink)
	core.GET("/orgs/:org/saved-views", ListSavedViews)
	core.POST("/orgs/:org/saved-views", CreateSavedView)
	core.DELETE("/orgs/:org/saved-views/:view", DeleteSavedView)

	core.GET("/orgs/:org/invites", ListInvites)
	core.POST("/orgs/:org/invites", CreateInvite)
	core.DELETE("/orgs/:org/invites/:invite", RevokeInvite)
	core.POST("/invites/accept", AcceptInvite)
}

// RequireAuth verifies the bearer access token against auth's JWKS.
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "an access token is required"})
			return
		}
		claims, err := verifier.Verify(c.Request.Context(), token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "invalid access token"})
			return
		}
		c.Set("actor", service.Actor{ID: claims.Subject, Type: claims.EntityType})
		c.Next()
	}
}

func actor(c *gin.Context) service.Actor {
	return c.MustGet("actor").(service.Actor)
}

func respond(c *gin.Context, status int, data any, err error) {
	var invalid *service.ValidationError
	switch {
	case err == nil:
		if data == nil {
			c.Status(status)
			return
		}
		c.JSON(status, data)
	case errors.As(err, &invalid):
		c.JSON(http.StatusBadRequest, gin.H{"message": invalid.Message})
	case errors.Is(err, service.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrForbidden), errors.Is(err, service.ErrUsersOnly), errors.Is(err, service.ErrSystemRole):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrSlugTaken), errors.Is(err, service.ErrRoleTaken), errors.Is(err, service.ErrAlreadyIn),
		errors.Is(err, service.ErrInviteExists), errors.Is(err, service.ErrLastOwner), errors.Is(err, service.ErrArchived), errors.Is(err, service.ErrDeviceTaken),
		errors.Is(err, service.ErrAlreadyConnected), errors.Is(err, service.ErrKafkaOff), errors.Is(err, service.ErrDashboardArchived), errors.Is(err, service.ErrStaleVersion), errors.Is(err, service.ErrStaleTemplate), errors.Is(err, service.ErrSavedViewTaken):
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrKafkaUnavailable):
		slog.Error("kafka topics", "path", c.FullPath(), "error", err)
		c.Header("Retry-After", "5")
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": service.ErrKafkaUnavailable.Error()})
	case errors.Is(err, service.ErrInvalidToken):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	default:
		slog.Error("request failed", "path", c.FullPath(), "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "internal server error"})
	}
}

// bind rejects bodies that are not valid JSON for the target.
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return false
	}
	return true
}
