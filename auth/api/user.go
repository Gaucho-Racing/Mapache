package api

import (
	"errors"
	"net/http"

	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gin-gonic/gin"
)

type createUserRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

func GetAllUsers(c *gin.Context) {
	Require(c, GetRequestEntityID(c) != "")
	users, err := service.GetAllUsers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, users)
}

func GetUser(c *gin.Context) {
	Require(c, GetRequestEntityID(c) != "")
	respondWithUser(c, http.StatusOK)(service.GetUser(c.Param("userID")))
}

func GetCurrentUser(c *gin.Context) {
	Require(c, GetRequestEntityID(c) != "")
	respondWithUser(c, http.StatusOK)(service.GetUser(GetRequestEntityID(c)))
}

// CreateUser is open signup until the admin interface exists.
func CreateUser(c *gin.Context) {
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "request body must be valid JSON"})
		return
	}
	respondWithUser(c, http.StatusCreated)(service.CreateUser(req.Email, req.Name, req.Password))
}

func UpdateUser(c *gin.Context) {
	userID := resolveUserID(c)
	Require(c, RequestUserHasID(c, userID))
	var req service.UserUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "request body must be valid JSON"})
		return
	}
	respondWithUser(c, http.StatusOK)(service.UpdateUser(userID, req))
}

func ChangePassword(c *gin.Context) {
	userID := resolveUserID(c)
	Require(c, RequestUserHasID(c, userID))
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "current_password and new_password are required"})
		return
	}
	err := service.ChangePassword(userID, req.CurrentPassword, req.NewPassword)
	switch {
	case errors.Is(err, service.ErrWrongPassword):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrPasswordLen):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
	default:
		c.Status(http.StatusNoContent)
	}
}

// resolveUserID lets "@me" stand in for the caller's own ID.
func resolveUserID(c *gin.Context) string {
	if id := c.Param("userID"); id != "@me" {
		return id
	}
	return GetRequestEntityID(c)
}

func respondWithUser(c *gin.Context, status int) func(any, error) {
	return func(user any, err error) {
		switch {
		case errors.Is(err, service.ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
		case errors.Is(err, service.ErrEmailTaken):
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		case errors.Is(err, service.ErrInvalidEmail), errors.Is(err, service.ErrInvalidName), errors.Is(err, service.ErrPasswordLen):
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		default:
			c.JSON(status, user)
		}
	}
}
