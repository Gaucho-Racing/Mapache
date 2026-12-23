package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/auth/config"
	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func Run() {
	router := InitializeRouter()
	InitializeRoutes(router)
	if err := router.Run(":" + config.Port); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}

func InitializeRouter() *gin.Engine {
	if config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowAllOrigins:  true,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Length", "Content-Type", "Authorization"},
		MaxAge:           12 * time.Hour,
		AllowCredentials: true,
	}))
	r.Use(AuthChecker())
	r.Use(UnauthorizedPanicHandler())
	return r
}

func InitializeRoutes(router *gin.Engine) {
	router.GET(fmt.Sprintf("/%s/ping", config.Service.PathPrefix()), Ping)
	router.POST("/auth/register", Register)
	router.POST("/auth/login", Login)
	router.POST("/auth/refresh", Refresh)
	router.POST("/auth/logout", Logout)
	router.POST("/auth/token", Token)
	router.PUT("/auth/password", ChangePassword)
	router.POST("/auth/email/verification", SendEmailVerification)
	router.POST("/auth/email/verification/confirm", ConfirmEmailVerification)
	router.GET(authtoken.JWKSPath, JWKS)
	router.POST("/internal/keys/introspect", IntrospectAPIKey)
}

func AuthChecker() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if ok {
			claims, err := service.ValidateJWT(token)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "invalid access token"})
				return
			}
			c.Set("Auth-EntityID", claims.Subject)
			c.Set("Auth-EntityType", string(claims.EntityType))
		}
		c.Next()
	}
}

func UnauthorizedPanicHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				if err == "Unauthorized" {
					c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "you are not authorized to access this resource"})
				} else {
					slog.Error("unexpected panic", "error", err)
					c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"message": "internal server error"})
				}
			}
		}()
		c.Next()
	}
}

func Require(c *gin.Context, condition bool) {
	if !condition {
		panic("Unauthorized")
	}
}

func GetRequestEntityID(c *gin.Context) string {
	return c.GetString("Auth-EntityID")
}
