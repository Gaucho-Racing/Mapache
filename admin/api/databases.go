package api

import (
	"net/http"
	"strconv"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gin-gonic/gin"
)

func Databases(c *gin.Context) {
	info, err := service.GetPostgresInfo(c.Request.Context())
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "databases", gin.H{"Title": "Databases", "Nav": "databases", "Postgres": info})
}

func Postgres(c *gin.Context) {
	info, err := service.GetPostgresInfo(c.Request.Context())
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "postgres", gin.H{"Title": "Postgres", "Nav": "databases", "Postgres": info})
}

func PostgresTable(c *gin.Context) {
	ctx := c.Request.Context()
	table, err := service.GetTable(ctx, c.Param("schema"), c.Param("table"))
	if err != nil {
		renderError(c, err)
		return
	}
	page := pageNumber(c)
	rows, err := service.GetRows(ctx, table, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, rows.More)
	render(c, http.StatusOK, "table", gin.H{
		"Title": table.Schema + "." + table.Name, "Nav": "databases", "Table": table, "Page": rows,
		"PrevURL": prev, "NextURL": next,
	})
}

func PostgresMigrations(c *gin.Context) {
	status, err := service.GetMigrationStatus(c.Request.Context())
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "migrations", gin.H{"Title": "Postgres migrations", "Nav": "databases", "Status": status})
}

func PostgresMigration(c *gin.Context) {
	version, err := strconv.ParseInt(c.Param("version"), 10, 64)
	if err != nil {
		renderError(c, service.ErrNotFound)
		return
	}
	migration, err := service.GetMigration(c.Request.Context(), version)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "migration", gin.H{"Title": migration.File, "Nav": "databases", "Migration": migration})
}

func PlanPostgresMigrations(c *gin.Context) {
	action, target, ok := migrationRequest(c, c.Query("action"), c.Query("version"))
	if !ok {
		return
	}
	plan, err := service.PlanMigrations(c.Request.Context(), action, target)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "migration_plan", gin.H{"Title": "Review migration", "Nav": "databases", "Plan": plan})
}

func RunPostgresMigrations(c *gin.Context) {
	action, target, ok := migrationRequest(c, c.PostForm("action"), c.PostForm("version"))
	if !ok {
		return
	}
	from, err := strconv.ParseInt(c.PostForm("from"), 10, 64)
	if err != nil {
		renderError(c, service.ErrInvalidMigration)
		return
	}
	results, err := service.RunMigrations(c.Request.Context(), action, target, from)
	if err != nil && results == nil {
		renderError(c, err)
		return
	}
	status := http.StatusOK
	if err != nil {
		status = http.StatusInternalServerError
	}
	render(c, status, "migration_result", gin.H{
		"Title": "Migration results", "Nav": "databases", "Action": action, "Results": results, "Error": err,
	})
}

func migrationRequest(c *gin.Context, rawAction, rawVersion string) (service.MigrationAction, int64, bool) {
	action := service.MigrationAction(rawAction)
	var target int64
	if action == service.MigrateUpTo {
		var err error
		if target, err = strconv.ParseInt(rawVersion, 10, 64); err != nil || target < 1 {
			renderError(c, service.ErrInvalidMigration)
			return "", 0, false
		}
	}
	return action, target, true
}
