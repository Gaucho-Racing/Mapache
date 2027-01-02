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
	initSessionKey()
	return gin.Default()
}

func InitializeRoutes(router *gin.Engine) {
	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		panic(err)
	}
	router.GET("/ping", Ping)
	router.StaticFS("/static", http.FS(static))
	router.GET("/auth/sign-in", SignIn)
	router.GET("/auth/google", StartGoogleSignIn)
	router.GET("/auth/callback", GoogleCallback)

	r := router.Group("/", RequireAdmin)
	registerSimulator(r)
	r.POST("/auth/sign-out", SignOut)
	r.GET("/", Overview)
	r.GET("/entities", Entities)
	r.GET("/entities/:entityID", Entity)
	r.POST("/entities/:entityID/disable", DisableEntity)
	r.POST("/entities/:entityID/enable", EnableEntity)
	r.POST("/entities/:entityID/keys/:keyID/revoke", RevokeAPIKey)
	r.GET("/orgs", Orgs)
	r.GET("/orgs/:orgID", Org)
	r.POST("/orgs/:orgID/rate-limits/:key", SetOrgRateLimit)
	r.POST("/orgs/:orgID/rate-limits/:key/reset", ResetOrgRateLimit)
	r.GET("/vehicles", Vehicles)
	r.GET("/vehicles/:vehicleID", Vehicle)
	r.GET("/devices", Devices)
	r.GET("/can-databases", CANDatabases)
	r.GET("/can-databases/:databaseID", CANDatabase)
	r.GET("/videos", Videos)
	r.GET("/videos/:videoID", Video)
	r.GET("/ingest", Ingest)
	r.GET("/rate-limits", RateLimits)
	r.POST("/rate-limits/overrides", CreateRateLimitOverride)
	r.GET("/sessions", Sessions)
	r.GET("/sessions/:sessionID", Session)
	r.POST("/sessions/:sessionID/revoke", RevokeSession)
	r.GET("/events", Events)
	r.GET("/flags", FeatureFlags)
	r.POST("/flags/:key/everyone", SetFlagEveryone)
	r.POST("/flags/:key/targets", AddFlagTarget)
	r.POST("/flags/:key/targets/remove", RemoveFlagTarget)
	r.GET("/jobs", Jobs)
	r.GET("/jobs/runs", JobRuns)
	r.GET("/jobs/runs/:runID", JobRun)
	r.POST("/jobs/runs/:runID/requeue", RequeueJob)
	r.POST("/jobs/runs/:runID/discard", DiscardJob)
	r.POST("/jobs/kinds/:kind/run", RunJobNow)
	r.POST("/jobs/kinds/:kind/pause", PauseJob)
	r.POST("/jobs/kinds/:kind/resume", ResumeJob)
	r.GET("/databases", Databases)
	r.GET("/databases/postgres", Postgres)
	r.GET("/databases/postgres/tables/:schema/:table", PostgresTable)
	r.GET("/databases/clickhouse", ClickHouse)
	r.GET("/databases/clickhouse/tables/:table", ClickHouseTable)
	for _, db := range service.Databases {
		prefix := "/databases/" + db.Key + "/migrations"
		r.GET(prefix, Migrations(db))
		r.GET(prefix+"/plan", PlanMigrations(db))
		r.POST(prefix+"/run", RunMigrations(db))
		r.GET(prefix+"/:version", Migration(db))
	}
	r.GET("/admins", Admins)
	r.POST("/admins", AddAdmin)
	r.POST("/admins/remove", RemoveAdmin)
	r.GET("/tokens", Tokens)
	r.POST("/tokens", Tokens)
}
