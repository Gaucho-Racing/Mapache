package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gin-gonic/gin"
)

type loginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

func Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "email and password are required"})
		return
	}
	session, err := service.Login(req.Email, req.Password, c.ClientIP(), c.Request.UserAgent())
	respondWithSession(c, session, err)
}

func Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "refresh_token is required"})
		return
	}
	session, err := service.Refresh(req.RefreshToken, c.ClientIP(), c.Request.UserAgent())
	respondWithSession(c, session, err)
}

func Logout(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "refresh_token is required"})
		return
	}
	if err := service.Logout(req.RefreshToken, c.ClientIP(), c.Request.UserAgent()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

type tokenRequest struct {
	APIKey string `json:"api_key" binding:"required"`
}

// Token exchanges a device or service account's API key for an access token.
func Token(c *gin.Context) {
	var req tokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "api_key is required"})
		return
	}
	token, err := service.ExchangeAPIKey(req.APIKey, c.ClientIP(), c.Request.UserAgent())
	switch {
	case errors.Is(err, service.ErrInvalidAPIKey):
		c.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrDisabled):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
	default:
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, token)
	}
}

// IntrospectAPIKey is mounted outside /auth, so the gateway never routes to it.
func IntrospectAPIKey(c *gin.Context) {
	var req tokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "api_key is required"})
		return
	}
	identity, err := service.IntrospectAPIKey(req.APIKey)
	switch {
	case errors.Is(err, service.ErrInvalidAPIKey):
		c.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrDisabled):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case err != nil:
		slog.Error("introspect api key", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "internal server error"})
	default:
		c.JSON(http.StatusOK, identity)
	}
}

func JWKS(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, service.JWKS())
}

func respondWithSession(c *gin.Context, session *service.Session, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidCredentials), errors.Is(err, service.ErrInvalidRefreshToken):
		c.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrDisabled):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
	default:
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, session)
	}
}
