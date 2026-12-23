package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gin-gonic/gin"
)

type confirmEmailRequest struct {
	Code string `json:"code" binding:"required"`
}

// SendEmailVerification accepts tokens for unverified accounts, which every
// other service refuses, so a new user can reach it.
func SendEmailVerification(c *gin.Context) {
	entityID := GetRequestEntityID(c)
	Require(c, entityID != "")
	sent, err := service.SendEmailVerification(c.Request.Context(), entityID)
	if err != nil {
		respondVerificationError(c, err)
		return
	}
	c.JSON(http.StatusOK, sent)
}

// ConfirmEmailVerification marks the address verified. The caller refreshes
// its session afterwards to get an access token that says so.
func ConfirmEmailVerification(c *gin.Context) {
	entityID := GetRequestEntityID(c)
	Require(c, entityID != "")
	var req confirmEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "code is required"})
		return
	}
	if err := service.ConfirmEmailVerification(entityID, req.Code); err != nil {
		respondVerificationError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func respondVerificationError(c *gin.Context, err error) {
	var retry *service.RetryError
	switch {
	case errors.As(err, &retry):
		c.Header("Retry-After", strconv.Itoa(retry.Seconds()))
		c.JSON(http.StatusTooManyRequests, gin.H{"message": err.Error(), "retry_after_seconds": retry.Seconds()})
	case errors.Is(err, service.ErrTooManyAttempts):
		c.JSON(http.StatusTooManyRequests, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrWrongCode):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrNoActiveCode):
		c.JSON(http.StatusGone, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrAlreadyVerified):
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrUsersOnly), errors.Is(err, service.ErrDisabled):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrSendFailed):
		c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
	default:
		slog.Error("email verification", "entity_id", GetRequestEntityID(c), "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "internal server error"})
	}
}
