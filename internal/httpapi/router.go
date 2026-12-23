package httpapi

import (
	"context"
	"crypto/rand"
	"net/http"

	"github.com/gin-gonic/gin"
)

func Router(check func(context.Context) error) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Header("X-Request-ID", rand.Text())
		c.Next()
	})
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ any) {
		fail(c, 500, "INTERNAL_ERROR", "Internal server error.")
	}))
	r.GET("/health", health)
	r.GET("/ready", readiness(check))
	r.NoRoute(func(c *gin.Context) { fail(c, http.StatusNotFound, "NOT_FOUND", "Route not found.") })
	return r
}

func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{
		"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID"),
	}})
}
