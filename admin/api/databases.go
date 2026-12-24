package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gin-gonic/gin"
)

func Databases(c *gin.Context) {
	ctx := c.Request.Context()
	info, err := service.GetPostgresInfo(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	data := gin.H{"Title": "Databases", "Nav": "databases", "Postgres": info}
	switch ch, err := service.GetClickHouseInfo(ctx); {
	case errors.Is(err, service.ErrNotConfigured):
	case err != nil:
		data["ClickHouseError"] = err.Error()
	default:
		data["ClickHouse"] = ch
	}
	render(c, http.StatusOK, "databases", data)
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

func ClickHouse(c *gin.Context) {
	info, err := service.GetClickHouseInfo(c.Request.Context())
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "clickhouse", gin.H{"Title": "ClickHouse", "Nav": "databases", "ClickHouse": info})
}

func ClickHouseTable(c *gin.Context) {
	table, err := service.GetClickHouseTable(c.Request.Context(), c.Param("table"))
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "clickhouse_table", gin.H{"Title": table.Name, "Nav": "databases", "Table": table})
}

func Migrations(db *service.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		status, err := service.GetMigrationStatus(c.Request.Context(), db)
		if err != nil {
			renderError(c, err)
			return
		}
		render(c, http.StatusOK, "migrations", gin.H{"Title": db.Label + " migrations", "Nav": "databases", "DB": db, "Status": status})
	}
}

func Migration(db *service.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		version, err := strconv.ParseInt(c.Param("version"), 10, 64)
		if err != nil {
			renderError(c, service.ErrNotFound)
			return
		}
		migration, err := service.GetMigration(c.Request.Context(), db, version)
		if err != nil {
			renderError(c, err)
			return
		}
		render(c, http.StatusOK, "migration", gin.H{"Title": migration.File, "Nav": "databases", "DB": db, "Migration": migration})
	}
}

func PlanMigrations(db *service.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		action, target, ok := migrationRequest(c, c.Query("action"), c.Query("version"))
		if !ok {
			return
		}
		plan, err := service.PlanMigrations(c.Request.Context(), db, action, target)
		if err != nil {
			renderError(c, err)
			return
		}
		render(c, http.StatusOK, "migration_plan", gin.H{"Title": "Review migration", "Nav": "databases", "DB": db, "Plan": plan})
	}
}

func RunMigrations(db *service.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		action, target, ok := migrationRequest(c, c.PostForm("action"), c.PostForm("version"))
		if !ok {
			return
		}
		from, err := strconv.ParseInt(c.PostForm("from"), 10, 64)
		if err != nil {
			renderError(c, service.ErrInvalidMigration)
			return
		}
		results, err := service.RunMigrations(c.Request.Context(), db, action, target, from)
		if err != nil && results == nil {
			renderError(c, err)
			return
		}
		what := fmt.Sprintf("%s %s from %d", db.Key, action, from)
		if action == service.MigrateUpTo {
			what = fmt.Sprintf("%s %s %d from %d", db.Key, action, target, from)
		}
		audit(c, model.AdminActionRunMigration, what)
		status := http.StatusOK
		if err != nil {
			status = http.StatusInternalServerError
		}
		render(c, status, "migration_result", gin.H{
			"Title": "Migration results", "Nav": "databases", "DB": db, "Action": action, "Results": results, "Error": err,
		})
	}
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
