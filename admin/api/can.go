package api

import (
	"net/http"
	"strings"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gin-gonic/gin"
)

func CANDatabases(c *gin.Context) {
	ctx := c.Request.Context()
	filter := service.CANDatabaseFilter{Query: strings.TrimSpace(c.Query("q")), OrgID: c.Query("org")}
	page := pageNumber(c)
	databases, more, err := service.ListCANDatabases(ctx, filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "can_databases", gin.H{
		"Title": "CAN Databases", "Nav": "can", "Filter": filter, "Orgs": orgs, "Databases": databases,
		"PrevURL": prev, "NextURL": next,
	})
}

func CANDatabase(c *gin.Context) {
	ctx := c.Request.Context()
	db, err := service.GetCANDatabase(ctx, c.Param("databaseID"))
	if err != nil {
		renderError(c, err)
		return
	}
	versions, err := service.ListCANVersions(ctx, db.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	proposals, err := service.ListCANProposals(ctx, db.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	rules, err := service.GetCANReviewRules(ctx, db.OrgID, db.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "can_database", gin.H{
		"Title": db.Name, "Nav": "can", "Database": db, "Versions": versions, "Proposals": proposals, "Rules": rules,
	})
}
