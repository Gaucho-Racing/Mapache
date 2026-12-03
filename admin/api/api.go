package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/web"
	"github.com/gin-gonic/gin"
)

func Run() {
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
	loadTemplates()
	return gin.Default()
}

func InitializeRoutes(router *gin.Engine) {
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		panic(err)
	}
	router.GET("/ping", Ping)
	router.StaticFS("/static", http.FS(static))
	router.GET("/", Overview)
	router.GET("/entities", Entities)
	router.GET("/entities/:entityID", Entity)
	router.POST("/entities/:entityID/disable", DisableEntity)
	router.POST("/entities/:entityID/enable", EnableEntity)
	router.GET("/sessions", Sessions)
	router.GET("/sessions/:sessionID", Session)
	router.POST("/sessions/:sessionID/revoke", RevokeSession)
	router.GET("/events", Events)
	router.GET("/tables", Tables)
	router.GET("/tables/:schema/:table", Table)
	router.GET("/tokens", Tokens)
	router.POST("/tokens", Tokens)
}
