package api

import (
	"net/http"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gin-gonic/gin"
)

// Ping only checks the database connection. Unlike other services, admin must
// stay reachable while the schema is behind, since it is where migrations run.
func Ping(c *gin.Context) {
	sqlDB, err := database.DB.DB()
	if err == nil {
		err = sqlDB.PingContext(c.Request.Context())
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}
