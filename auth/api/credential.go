package api

import (
	"errors"
	"net/http"

	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gin-gonic/gin"
)

type registerRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

// Register is open signup until the admin interface exists.
func Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "email and password are required"})
		return
	}
	credential, err := service.Register(req.Email, req.Password)
	switch {
	case errors.Is(err, service.ErrEmailTaken):
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrInvalidEmail), errors.Is(err, service.ErrPasswordLen):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
	default:
		c.JSON(http.StatusCreated, credential)
	}
}

func ChangePassword(c *gin.Context) {
	entityID := GetRequestEntityID(c)
	Require(c, entityID != "")
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "current_password and new_password are required"})
		return
	}
	err := service.ChangePassword(entityID, req.CurrentPassword, req.NewPassword, c.ClientIP(), c.Request.UserAgent())
	switch {
	case errors.Is(err, service.ErrWrongPassword):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrPasswordLen), errors.Is(err, service.ErrNoPasswordSet):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
	default:
		c.Status(http.StatusNoContent)
	}
}
