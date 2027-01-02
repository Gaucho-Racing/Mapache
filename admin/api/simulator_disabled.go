//go:build !devsim

package api

import "github.com/gin-gonic/gin"

func simulatorEnabled() bool             { return false }
func registerSimulator(*gin.RouterGroup) {}
