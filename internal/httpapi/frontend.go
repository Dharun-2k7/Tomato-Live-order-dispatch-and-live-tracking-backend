package httpapi

import (
	"github.com/gin-gonic/gin"
	"os"
	"path/filepath"
)

// Explicit SPA entry points keep unmatched /api requests on the JSON 404 handler.
func Frontend(r *gin.Engine, dir string) {
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		return
	}
	page := func(c *gin.Context) { c.Header("Cache-Control", "no-cache"); c.File(index) }
	for _, path := range []string{"/", "/login", "/register", "/profile", "/customer", "/customer/orders/:id", "/restaurant", "/admin", "/rider", "/demo", "/restaurants", "/restaurant/:id", "/cart", "/checkout", "/orders", "/track/:id", "/restaurant-dashboard"} {
		r.GET(path, page)
	}
	r.Static("/assets", filepath.Join(dir, "assets"))
	r.Static("/food", filepath.Join(dir, "food"))
	r.StaticFile("/tomato.svg", filepath.Join(dir, "tomato.svg"))
}
