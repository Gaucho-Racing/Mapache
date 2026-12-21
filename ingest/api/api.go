package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gin-gonic/gin"
)

var (
	resolver *service.Resolver
	limiter  *service.Limiter
)

func Run() {
	resolver = service.NewResolver(config.AuthServiceURL, config.CoreServiceURL, config.Issuer, config.CacheTTL)
	limiter = service.NewLimiter(service.LimiterConfig{
		RequestsPerMinute:       config.RequestsPerMinute,
		RequestBurst:            config.RequestBurst,
		ReadingsPerMinute:       config.ReadingsPerMinute,
		ReadingsBurst:           config.ReadingsBurst,
		ConcurrentUploadsPerKey: config.ConcurrentUploadsPerKey,
		MaxConcurrentUploads:    config.MaxConcurrentUploads,
	})
	router := InitializeRouter()
	InitializeRoutes(router)
	server := &http.Server{
		Addr:              ":" + config.Port,
		Handler:           router,
		ReadHeaderTimeout: 30 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}

func InitializeRouter() *gin.Engine {
	if config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	return gin.Default()
}

func InitializeRoutes(router *gin.Engine) {
	router.GET(fmt.Sprintf("/%s/ping", config.Service.PathPrefix()), Ping)
	router.POST("/ingest/signals", UploadSignals)
}
