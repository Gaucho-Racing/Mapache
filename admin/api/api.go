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
	admin := router.Group("/" + config.Service.PathPrefix())
	admin.GET("/ping", Ping)
	admin.StaticFS("/static", http.FS(static))
	admin.GET("/", Overview)
	admin.GET("/entities", Entities)
	admin.GET("/entities/:entityID", Entity)
	admin.POST("/entities/:entityID/disable", DisableEntity)
	admin.POST("/entities/:entityID/enable", EnableEntity)
	admin.GET("/sessions", Sessions)
	admin.POST("/sessions/families/:familyID/revoke", RevokeFamily)
	admin.GET("/events", Events)
	admin.GET("/tables", Tables)
	admin.GET("/tables/:schema/:table", Table)
}
