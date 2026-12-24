package api

import (
	"errors"
	"net/http"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gin-gonic/gin"
)

func Admins(c *gin.Context) {
	ctx := c.Request.Context()
	admins, err := service.ListAdmins(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	page := pageNumber(c)
	events, more, err := service.ListAuditEvents(ctx, c.Query("actor"), page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "admins", gin.H{
		"Title": "Admins", "Nav": "admins", "Admins": admins, "Actor": c.Query("actor"),
		"Events": events, "PrevURL": prev, "NextURL": next,
	})
}

func AddAdmin(c *gin.Context) {
	email, added, err := service.AddAdmin(c.Request.Context(), c.PostForm("email"), currentAdmin(c))
	if err != nil {
		renderAdminError(c, err)
		return
	}
	if added {
		audit(c, model.AdminActionAddAdmin, email)
	}
	c.Redirect(http.StatusSeeOther, link("/admins"))
}

func RemoveAdmin(c *gin.Context) {
	email, err := service.RemoveAdmin(c.Request.Context(), c.PostForm("email"), currentAdmin(c))
	if err != nil {
		renderAdminError(c, err)
		return
	}
	audit(c, model.AdminActionRemoveAdmin, email)
	c.Redirect(http.StatusSeeOther, link("/admins"))
}

func renderAdminError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrInvalidAdmin) || errors.Is(err, service.ErrRemoveSelf) || errors.Is(err, service.ErrBootstrapOnly) {
		render(c, http.StatusBadRequest, "error", gin.H{"Title": "Can't change admins", "Message": err.Error()})
		return
	}
	renderError(c, err)
}
