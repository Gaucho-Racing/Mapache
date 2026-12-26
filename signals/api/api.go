package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/signals/config"
	"github.com/gin-gonic/gin"
)

var (
	resolver *credential.Resolver
	jobs     *queue.Client
)

// Run serves until ctx is done, then drains requests for up to 10 seconds.
func Run(ctx context.Context, jobsClient *queue.Client) error {
	jobs = jobsClient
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

	internal := router.Group("/internal/orgs/:org/vehicles/:vehicle")
	internal.GET("/extent", InternalExtent)
	internal.GET("/series", InternalSeries)
	internal.GET("/activity", InternalActivity)

	vehicle := router.Group("/signals/orgs/:org/vehicles/:vehicle")
	vehicle.GET("/signals", ListSignals)
	vehicle.GET("/series", ReadSeries)
	vehicle.GET("/universal", ListUniversal)
	vehicle.PUT("/universal/:name", SetMapping)
	vehicle.DELETE("/universal/:name", ResetMapping)
}
