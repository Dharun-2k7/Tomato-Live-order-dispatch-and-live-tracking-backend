package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func readiness(check func(context.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		if err := check(ctx); err != nil {
			fail(c, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "Database is not ready.")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready", "database": "connected", "postgis": "enabled"})
	}
}
