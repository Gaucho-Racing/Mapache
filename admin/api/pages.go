package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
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
	data := gin.H{
		"Title": "Overview", "Nav": "overview", "Overview": overview, "Events": events,
		"Ingest": loadIngest(ctx, service.IngestFilter{Range: "24h"}),
	}
	if frames, err := service.CountCANFrames(ctx); err == nil {
		data["Frames"] = &frames
	}
	render(c, http.StatusOK, "overview", data)
}

func Entities(c *gin.Context) {
	filter := service.EntityFilter{Query: strings.TrimSpace(c.Query("q")), Type: c.Query("type")}
	page := pageNumber(c)
	entities, more, err := service.ListEntities(c.Request.Context(), filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "entities", gin.H{
		"Title": "Entities", "Nav": "entities", "Filter": filter, "Types": service.EntityTypes, "Entities": entities, "PrevURL": prev, "NextURL": next,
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
	sessions, _, err := service.ListSessions(ctx, service.SessionFilter{EntityID: entityID}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	events, _, err := service.ListEvents(ctx, service.EventFilter{EntityID: entityID}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListEntityOrgs(ctx, entityID)
	if err != nil {
		renderError(c, err)
		return
	}
	device, err := service.GetDevice(ctx, entityID)
	if err != nil {
		renderError(c, err)
		return
	}
	keys, err := service.ListAPIKeys(ctx, entityID)
	if err != nil {
		renderError(c, err)
		return
	}
	data := gin.H{
		"Title": entity.ID, "Nav": "entities", "Entity": entity, "Sessions": sessions, "Events": events, "Orgs": orgs,
		"Device": device, "Keys": keys,
	}
	if device != nil {
		if data["Connections"], err = service.ListDeviceConnections(ctx, entityID); err != nil {
			renderError(c, err)
			return
		}
		if data["Videos"], _, err = service.ListVideos(ctx, service.VideoFilter{DeviceID: entityID}, 1); err != nil {
			renderError(c, err)
			return
		}
		data["Ingest"] = loadIngest(ctx, service.IngestFilter{OrgID: device.OrgID, DeviceID: entityID, Range: "24h"})
	}
	render(c, http.StatusOK, "entity", data)
}

func Orgs(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	page := pageNumber(c)
	orgs, more, err := service.ListOrgs(c.Request.Context(), query, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "orgs", gin.H{
		"Title": "Organizations", "Nav": "orgs", "Query": query, "Orgs": orgs, "PrevURL": prev, "NextURL": next,
	})
}

func Org(c *gin.Context) {
	ctx := c.Request.Context()
	orgID := c.Param("orgID")
	org, err := service.GetOrg(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	members, err := service.ListOrgMembers(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	roles, err := service.ListOrgRoles(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	invites, err := service.ListOrgInvites(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	inviteCodes, err := service.ListOrgInviteCodes(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	vehicles, err := service.ListOrgVehicles(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	devices, err := service.ListOrgDevices(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	limits, err := service.ListOrgRateLimits(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	canDatabases, err := service.ListOrgCANDatabases(ctx, orgID)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "org", gin.H{
		"CANDatabases": canDatabases,
		"Title":        org.Name, "Nav": "orgs", "Org": org, "Members": members, "Roles": roles, "Invites": invites, "InviteCodes": inviteCodes,
		"Vehicles": vehicles, "Devices": devices, "RateLimits": limits,
		"Usage": service.GetOrgRateLimitUsage(ctx, orgID, limits),
	})
}

func DisableEntity(c *gin.Context) { setDisabled(c, true) }

func EnableEntity(c *gin.Context) { setDisabled(c, false) }

func setDisabled(c *gin.Context, disabled bool) {
	entityID := c.Param("entityID")
	if err := service.SetDisabled(c.Request.Context(), entityID, disabled, c.ClientIP(), c.Request.UserAgent()); err != nil {
		renderError(c, err)
		return
	}
	action := model.AdminActionEnableEntity
	if disabled {
		action = model.AdminActionDisableEntity
	}
	audit(c, action, entityID)
	c.Redirect(http.StatusSeeOther, link("/entities/"+entityID))
}

func RevokeAPIKey(c *gin.Context) {
	entityID := c.Param("entityID")
	if err := service.RevokeAPIKey(c.Request.Context(), entityID, c.Param("keyID")); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionRevokeAPIKey, c.Param("keyID"))
	c.Redirect(http.StatusSeeOther, link("/entities/"+entityID))
}

func RateLimits(c *gin.Context) {
	ctx := c.Request.Context()
	overrides, err := service.ListRateLimitOverrides(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "rate_limits", gin.H{
		"Title": "Rate limits", "Nav": "rate-limits", "Catalog": ratelimit.Catalog, "Overrides": overrides, "Orgs": orgs,
	})
}

func CreateRateLimitOverride(c *gin.Context) {
	orgID, err := service.ResolveOrg(c.Request.Context(), strings.TrimSpace(c.PostForm("org")))
	if err != nil {
		renderError(c, err)
		return
	}
	saveRateLimit(c, orgID, c.PostForm("limit"))
}

func SetOrgRateLimit(c *gin.Context) {
	saveRateLimit(c, c.Param("orgID"), c.Param("key"))
}

func saveRateLimit(c *gin.Context, orgID, key string) {
	l, ok := ratelimit.Lookup(key)
	if !ok {
		renderError(c, service.ErrNotFound)
		return
	}
	var v ratelimit.Value
	var err error
	if l.Kind == ratelimit.KindRate {
		if v.PerMinute, err = formInt(c, "per_minute"); err != nil {
			renderError(c, err)
			return
		}
	}
	if v.Burst, err = formInt(c, "burst"); err != nil {
		renderError(c, err)
		return
	}
	if err := service.SetOrgRateLimit(c.Request.Context(), orgID, key, v); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionSetRateLimit, fmt.Sprintf("%s %s per_minute=%d burst=%d", orgID, key, v.PerMinute, v.Burst))
	c.Redirect(http.StatusSeeOther, returnTo(c, "/orgs/"+orgID+"#rate-limits"))
}

func ResetOrgRateLimit(c *gin.Context) {
	orgID := c.Param("orgID")
	if err := service.ResetOrgRateLimit(c.Request.Context(), orgID, c.Param("key")); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionResetRateLimit, orgID+" "+c.Param("key"))
	c.Redirect(http.StatusSeeOther, returnTo(c, "/orgs/"+orgID+"#rate-limits"))
}

func returnTo(c *gin.Context, fallback string) string {
	target := c.Query("return")
	if !strings.HasPrefix(target, link("/")) || strings.HasPrefix(target, "//") {
		return link(fallback)
	}
	return target
}

// formInt accepts digits with thousands separators, as the form displays them.
func formInt(c *gin.Context, field string) (int64, error) {
	raw := strings.NewReplacer(",", "", "_", "", " ", "").Replace(c.PostForm(field))
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be a whole number", service.ErrInvalidRateLimit, strings.ReplaceAll(field, "_", " "))
	}
	return n, nil
}

func Sessions(c *gin.Context) {
	filter := service.SessionFilter{
		EntityID: strings.TrimSpace(c.Query("entity")),
		Status:   c.Query("status"),
	}
	page := pageNumber(c)
	sessions, more, err := service.ListSessions(c.Request.Context(), filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "sessions", gin.H{
		"Title": "Sessions", "Nav": "sessions", "Filter": filter, "Statuses": service.SessionStatuses,
		"Sessions": sessions, "PrevURL": prev, "NextURL": next,
	})
}

func Session(c *gin.Context) {
	ctx := c.Request.Context()
	sessionID := c.Param("sessionID")
	session, err := service.GetSession(ctx, sessionID)
	if err != nil {
		renderError(c, err)
		return
	}
	tokens, err := service.ListRefreshTokens(ctx, sessionID)
	if err != nil {
		renderError(c, err)
		return
	}
	events, _, err := service.ListEvents(ctx, service.EventFilter{SessionID: sessionID}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "session", gin.H{
		"Title": session.ID, "Nav": "sessions", "Session": session, "Tokens": tokens, "Events": events,
	})
}

func RevokeSession(c *gin.Context) {
	sessionID := c.Param("sessionID")
	if err := service.RevokeSession(c.Request.Context(), sessionID, c.ClientIP(), c.Request.UserAgent()); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionRevokeSession, sessionID)
	c.Redirect(http.StatusSeeOther, returnTo(c, "/sessions/"+sessionID))
}

func Events(c *gin.Context) {
	filter := service.EventFilter{
		Event:     c.Query("event"),
		EntityID:  strings.TrimSpace(c.Query("entity")),
		SessionID: strings.TrimSpace(c.Query("session")),
		Email:     strings.TrimSpace(c.Query("email")),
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

// Tokens takes tokens by POST only, so they never land in URLs or access logs.
func Tokens(c *gin.Context) {
	data := gin.H{"Title": "Tokens", "Nav": "tokens"}
	if raw := c.PostForm("token"); strings.TrimSpace(raw) != "" {
		data["Token"] = raw
		data["Inspection"] = service.InspectToken(c.Request.Context(), raw)
	}
	render(c, http.StatusOK, "tokens", data)
}
