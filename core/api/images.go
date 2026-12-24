package api

import (
	"errors"
	"io"
	"net/http"

	"github.com/gaucho-racing/mapache/core/service"
	"github.com/gin-gonic/gin"
)

func GetUploads(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"images": service.UploadsEnabled()})
}

func SetMyAvatar(c *gin.Context) {
	body, ok := readImage(c)
	if !ok {
		return
	}
	user, err := service.SetAvatar(c.Request.Context(), actor(c), body)
	respond(c, http.StatusOK, user, err)
}

func RemoveMyAvatar(c *gin.Context) {
	user, err := service.RemoveAvatar(actor(c))
	respond(c, http.StatusOK, user, err)
}

func SetOrgLogo(c *gin.Context) {
	body, ok := readImage(c)
	if !ok {
		return
	}
	org, err := service.SetOrgLogo(c.Request.Context(), actor(c), c.Param("org"), body)
	respond(c, http.StatusOK, org, err)
}

func RemoveOrgLogo(c *gin.Context) {
	org, err := service.RemoveOrgLogo(actor(c), c.Param("org"))
	respond(c, http.StatusOK, org, err)
}

func readImage(c *gin.Context) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxImageBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "image must be at most 2 MB"})
		return nil, false
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return nil, false
	}
	return body, true
}
