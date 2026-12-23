package httpapi

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
	swagger "github.com/swaggo/files/v2"
)

//go:embed openapi.yaml
var specification []byte

func docs(r *gin.Engine) {
	r.GET("/docs", func(c *gin.Context) {
		c.Data(200, "text/html; charset=utf-8", []byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Tomato Live API</title>
<link rel="stylesheet" href="/docs/swagger-ui.css"></head>
<body><div id="swagger-ui"></div><script src="/docs/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url:'/docs/openapi.yaml',dom_id:'#swagger-ui',validatorUrl:null})</script></body></html>`))
	})
	r.GET("/docs/openapi.yaml", func(c *gin.Context) { c.Data(200, "application/yaml", specification) })
	for _, name := range []string{"swagger-ui.css", "swagger-ui-bundle.js"} {
		r.GET("/docs/"+name, func(c *gin.Context) { c.FileFromFS("/"+name, http.FS(swagger.FS)) })
	}
}
