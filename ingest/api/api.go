package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	kafkaingest "github.com/gaucho-racing/mapache/ingest/kafka"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gin-gonic/gin"
)

var (
	resolver *service.Resolver
	limiter  *service.Limiter
	recorder *service.Recorder
	schemas  *service.CANSchemas
	kafka    *kafkaingest.Consumer
)

func Init() (*service.Resolver, *service.Limiter, *service.Recorder, *service.CANSchemas) {
	resolver = service.NewResolver(config.AuthServiceURL, config.CoreServiceURL, config.Issuer, config.CacheTTL)
	schemas = service.NewCANSchemas(config.CoreServiceURL, config.CacheTTL)
	limiter = service.NewLimiter(database.Valkey, config.MaxConcurrentUploads)
	recorder = service.StartRecorder(database.CH, service.RecorderLimits{
		FlushInterval:     config.ActivityFlushInterval,
		ProblemsPerMinute: config.ProblemsPerKeyMinute,
		MaxProblems:       config.MaxBufferedProblems,
		ErrorsPerProblem:  config.ErrorsPerProblem,
	})
	return resolver, limiter, recorder, schemas
}

// Run serves the API. kafkaConsumer is nil when Kafka ingest is off.
func Run(kafkaConsumer *kafkaingest.Consumer) {
	kafka = kafkaConsumer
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
	router.POST("/ingest/frames", UploadFrames)
	router.GET("/ingest/orgs/:org/activity", GetActivity)
	router.GET("/ingest/orgs/:org/problems", ListProblems)
	router.GET("/ingest/orgs/:org/vehicles/:vehicle/summary", GetVehicleSummary)
	router.POST("/internal/mqtt/auth", MQTTAuth)
	router.PUT("/internal/kafka/keys/:key", ProvisionKafkaKey)
	router.DELETE("/internal/kafka/keys/:key", DeprovisionKafkaKey)
	router.DELETE("/internal/kafka/keys/:key/access", RevokeKafkaAccess)
}
