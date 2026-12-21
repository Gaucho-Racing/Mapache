package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/service"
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
	router.POST("/entities/:entityID/keys/:keyID/revoke", RevokeAPIKey)
	router.GET("/orgs", Orgs)
	router.GET("/orgs/:orgID", Org)
	router.POST("/orgs/:orgID/rate-limits/:key", SetOrgRateLimit)
	router.POST("/orgs/:orgID/rate-limits/:key/reset", ResetOrgRateLimit)
	router.GET("/rate-limits", RateLimits)
	router.POST("/rate-limits/overrides", CreateRateLimitOverride)
	router.GET("/sessions", Sessions)
	router.GET("/sessions/:sessionID", Session)
	router.POST("/sessions/:sessionID/revoke", RevokeSession)
	router.GET("/events", Events)
	router.GET("/databases", Databases)
	router.GET("/databases/postgres", Postgres)
	router.GET("/databases/postgres/tables/:schema/:table", PostgresTable)
	router.GET("/databases/clickhouse", ClickHouse)
	router.GET("/databases/clickhouse/tables/:table", ClickHouseTable)
	for _, db := range service.Databases {
		prefix := "/databases/" + db.Key + "/migrations"
		router.GET(prefix, Migrations(db))
		router.GET(prefix+"/plan", PlanMigrations(db))
		router.POST(prefix+"/run", RunMigrations(db))
		router.GET(prefix+"/:version", Migration(db))
	}
	router.GET("/tokens", Tokens)
	router.POST("/tokens", Tokens)
}
