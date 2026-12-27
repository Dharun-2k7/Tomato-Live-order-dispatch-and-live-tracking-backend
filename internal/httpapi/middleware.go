package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/gin-gonic/gin"
)

// Decode exactly one small JSON object and reject unexpected fields.
func validate[T any](valid func(*T) bool, next func(*gin.Context, T)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body T
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
		decoder.DisallowUnknownFields()
		if c.ContentType() != "application/json" || decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF {
			fail(c, 400, "INVALID_JSON", "Send one JSON object with the documented fields.")
			return
		}
		if !valid(&body) {
			fail(c, 422, "INVALID_INPUT", "Check the required fields and allowed values.")
			return
		}
		next(c, body)
	}
}

func authenticate(tokens auth.Tokens) gin.HandlerFunc {
	return func(c *gin.Context) {
		fields := strings.Fields(c.GetHeader("Authorization"))
		if len(c.Request.Header.Values("Authorization")) == 1 && len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
			claims, err := tokens.Verify(fields[1])
			if err == nil {
				c.Set("subject", claims.Subject)
				c.Set("role", claims.Role)
				c.Set("tour", claims.Tour)
				c.Set("expires", claims.ExpiresAt.Time)
				c.Next()
				return
			}
		}
		c.Header("WWW-Authenticate", "Bearer")
		fail(c, 401, "UNAUTHORIZED", "A valid bearer token is required.")
	}
}

func requireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !slices.Contains(roles, c.GetString("role")) {
			fail(c, 403, "FORBIDDEN", "Role does not allow this action.")
			return
		}
		c.Next()
	}
}

// Use only where the path parameter identifies the user directly.
func requireOwner(param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param(param)
		if id == "" || id != c.GetString("subject") {
			fail(c, 403, "FORBIDDEN", "This resource belongs to another user.")
			return
		}
		c.Next()
	}
}
