package api

import (
	"net/http"

	"github.com/gaucho-racing/mapache/auth/config"
	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
	"github.com/gin-gonic/gin"
)

// Ping doubles as the readiness probe: it fails until the migrations this
// build needs have been applied.
func Ping(c *gin.Context) {
	sqlDB, err := database.DB.DB()
	if err == nil {
		err = dbversion.Require(c.Request.Context(), sqlDB, config.SchemaVersion)
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}
