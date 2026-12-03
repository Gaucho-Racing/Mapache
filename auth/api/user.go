package api

import (
	"errors"
	"net/http"

	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gin-gonic/gin"
)

func GetCurrentUser(c *gin.Context) {
	Require(c, GetRequestEntityID(c) != "")
	user, err := service.GetUser(GetRequestEntityID(c))
	if errors.Is(err, service.ErrUserNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, user)
}
