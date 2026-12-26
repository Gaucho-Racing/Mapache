package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
	"github.com/gaucho-racing/mapache/sessions/config"
	"github.com/gaucho-racing/mapache/sessions/database"
	"github.com/gaucho-racing/mapache/sessions/service"
	"github.com/gin-gonic/gin"
)

var (
	deps     service.Deps
	resolver *credential.Resolver
)

// Run serves until ctx is done, then drains requests for up to 10 seconds.
func Run(ctx context.Context, d service.Deps) error {
	deps = d
	resolver = credential.NewResolver(config.AuthServiceURL, config.CoreServiceURL, config.Issuer, config.CacheTTL)
	if config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.Default()
	InitializeRoutes(router)
	server := &http.Server{
		Addr:              ":" + config.Port,
		Handler:           router,
		ReadHeaderTimeout: 30 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Warn("http shutdown", "error", err)
		}
	}()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func InitializeRoutes(router *gin.Engine) {
	router.GET(fmt.Sprintf("/%s/ping", config.Service.PathPrefix()), Ping)

	vehicle := router.Group("/sessions/orgs/:org/vehicles/:vehicle")
	vehicle.GET("/sessions", ListSessions)
	vehicle.POST("/sessions", CreateSession)
	vehicle.GET("/settings", GetSettings)
	vehicle.PUT("/settings", SaveSettings)

	session := router.Group("/sessions/orgs/:org/sessions/:session")
	session.GET("", GetSession)
	session.GET("/neighbors", GetNeighbors)
	session.PATCH("", UpdateSession)
	session.POST("/split", SplitSession)
	session.POST("/merge", MergeSessions)
	session.POST("/dismiss", DismissSession)
	session.POST("/reset", ResetSession)
}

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
