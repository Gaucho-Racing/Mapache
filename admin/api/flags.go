package api

import (
	"net/http"
	"strings"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gin-gonic/gin"
)

func FeatureFlags(c *gin.Context) {
	ctx := c.Request.Context()
	flags, err := service.ListFlags(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "flags", gin.H{"Title": "Feature flags", "Nav": "flags", "Flags": flags, "Orgs": orgs})
}

func SetFlagEveryone(c *gin.Context) {
	key, on := c.Param("key"), c.PostForm("everyone") == "on"
	if err := service.SetFlagEveryone(c.Request.Context(), key, on); err != nil {
		renderError(c, err)
		return
	}
	state := "off"
	if on {
		state = "on"
	}
	audit(c, model.AdminActionSetFlag, key+" everyone="+state)
	c.Redirect(http.StatusSeeOther, link("/flags#"+key))
}

func AddFlagTarget(c *gin.Context) {
	key := c.Param("key")
	target, err := service.AddFlagTarget(c.Request.Context(), key, c.PostForm("target"))
	if err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionAddFlagTarget, key+" "+target)
	c.Redirect(http.StatusSeeOther, link("/flags#"+key))
}

func RemoveFlagTarget(c *gin.Context) {
	key := c.Param("key")
	email, orgID := strings.TrimSpace(c.PostForm("email")), strings.TrimSpace(c.PostForm("org_id"))
	if err := service.RemoveFlagTarget(c.Request.Context(), key, email, orgID); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionRemoveFlag, key+" "+email+orgID)
	c.Redirect(http.StatusSeeOther, link("/flags#"+key))
}
