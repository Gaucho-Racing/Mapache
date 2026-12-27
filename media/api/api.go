package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gaucho-racing/mapache/media/config"
	"github.com/gaucho-racing/mapache/media/storage"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/gin-gonic/gin"
)

var (
	resolver *credential.Resolver
	store    *storage.Store
)

func Run(s *storage.Store) {
	store = s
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
	if err := server.ListenAndServe(); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}

func InitializeRoutes(router *gin.Engine) {
	router.GET(fmt.Sprintf("/%s/ping", config.Service.PathPrefix()), Ping)

	router.POST("/media/videos", CreateVideo)
	router.PUT("/media/videos/:video/init", RequestInitUpload)
	router.POST("/media/videos/:video/init/complete", CompleteInitUpload)
	router.PUT("/media/videos/:video/segments/:seq", RequestSegmentUpload)
	router.POST("/media/videos/:video/segments/:seq/complete", CompleteSegmentUpload)
	router.POST("/media/videos/:video/finish", FinishVideo)

	router.POST("/media/live/publish", PublishLive)

	router.GET("/media/orgs/:org/vehicles/:vehicle/videos", ListVideos)
	router.POST("/media/orgs/:org/vehicles/:vehicle/live/watch", WatchLive)
	router.GET("/media/orgs/:org/videos/:video", GetVideo)
	router.GET("/media/orgs/:org/videos/:video/playlist.m3u8", GetPlaylist)
	router.GET("/media/orgs/:org/videos/:video/playlists/:playlist", GetVariantPlaylist)
}
