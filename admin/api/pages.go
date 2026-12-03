package api

import (
	"net/http"
	"strings"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gin-gonic/gin"
)

func Overview(c *gin.Context) {
	ctx := c.Request.Context()
	overview, err := service.GetOverview(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	events, _, err := service.ListEvents(ctx, service.EventFilter{}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	if len(events) > 20 {
		events = events[:20]
	}
	render(c, http.StatusOK, "overview", gin.H{"Title": "Overview", "Nav": "overview", "Overview": overview, "Events": events})
}

func Entities(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	page := pageNumber(c)
	entities, more, err := service.ListEntities(c.Request.Context(), query, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "entities", gin.H{
		"Title": "Entities", "Nav": "entities", "Query": query, "Entities": entities, "PrevURL": prev, "NextURL": next,
	})
}

func Entity(c *gin.Context) {
	ctx := c.Request.Context()
	entityID := c.Param("entityID")
	entity, err := service.GetEntity(ctx, entityID)
	if err != nil {
		renderError(c, err)
		return
	}
	families, err := service.ListSessionFamilies(ctx, entityID)
	if err != nil {
		renderError(c, err)
		return
	}
	events, _, err := service.ListEvents(ctx, service.EventFilter{EntityID: entityID}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "entity", gin.H{
		"Title": entity.ID, "Nav": "entities", "Entity": entity, "Families": families, "Events": events,
	})
}

func DisableEntity(c *gin.Context) { setDisabled(c, true) }

func EnableEntity(c *gin.Context) { setDisabled(c, false) }

func setDisabled(c *gin.Context, disabled bool) {
	entityID := c.Param("entityID")
	if err := service.SetDisabled(c.Request.Context(), entityID, disabled); err != nil {
		renderError(c, err)
		return
	}
	c.Redirect(http.StatusSeeOther, link("/entities/"+entityID))
}

func Sessions(c *gin.Context) {
	filter := service.TokenFilter{
		EntityID: strings.TrimSpace(c.Query("entity")),
		FamilyID: strings.TrimSpace(c.Query("family")),
		Status:   c.Query("status"),
	}
	page := pageNumber(c)
	tokens, more, err := service.ListRefreshTokens(c.Request.Context(), filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "sessions", gin.H{
		"Title": "Sessions", "Nav": "sessions", "Filter": filter, "Statuses": service.SessionStatuses,
		"Tokens": tokens, "PrevURL": prev, "NextURL": next,
	})
}

func RevokeFamily(c *gin.Context) {
	familyID := c.Param("familyID")
	if err := service.RevokeFamily(c.Request.Context(), familyID); err != nil {
		renderError(c, err)
		return
	}
	target := c.Query("return")
	if !strings.HasPrefix(target, link("/")) || strings.HasPrefix(target, "//") {
		target = link("/sessions?family=" + familyID)
	}
	c.Redirect(http.StatusSeeOther, target)
}

func Events(c *gin.Context) {
	filter := service.EventFilter{
		Event:    c.Query("event"),
		EntityID: strings.TrimSpace(c.Query("entity")),
		Email:    strings.TrimSpace(c.Query("email")),
	}
	page := pageNumber(c)
	events, more, err := service.ListEvents(c.Request.Context(), filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "events", gin.H{
		"Title": "Events", "Nav": "events", "Filter": filter, "Kinds": service.EventKinds,
		"Events": events, "PrevURL": prev, "NextURL": next,
	})
}

func Tables(c *gin.Context) {
	tables, err := service.ListTables(c.Request.Context())
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "tables", gin.H{"Title": "Tables", "Nav": "tables", "Tables": tables})
}

func Table(c *gin.Context) {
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
		"Title": table.Schema + "." + table.Name, "Nav": "tables", "Table": table, "Page": rows,
		"PrevURL": prev, "NextURL": next,
	})
}
