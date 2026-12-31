package api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/query/config"
	"github.com/gaucho-racing/mapache/query/service"
	"github.com/gin-gonic/gin"
)

var (
	resolver *credential.Resolver
	hub      *service.Hub
)

// Run serves until ctx is done, then drains requests for up to 10 seconds.
// Live connections end with ctx.
func Run(ctx context.Context, h *service.Hub) error {
	hub = h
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
		BaseContext:       func(net.Listener) context.Context { return ctx },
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
	router.GET("/query/catalog", Catalog)

	internal := router.Group("/internal/orgs/:org/vehicles/:vehicle")
	internal.GET("/extent", InternalExtent)
	internal.GET("/series", InternalSeries)
	internal.GET("/activity", InternalActivity)

	vehicle := router.Group("/query/orgs/:org/vehicles/:vehicle")
	vehicle.GET("/signals", ListSignals)
	vehicle.GET("/series", ReadSeries)
	vehicle.POST("/metrics", Metrics)
	vehicle.POST("/sql", SQL)
	vehicle.GET("/live", Live)
}
