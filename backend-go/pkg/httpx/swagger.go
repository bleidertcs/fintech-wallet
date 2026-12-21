package httpx

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// RegisterSwaggerRoutes mounts lightweight Swagger UI + OpenAPI 3.0.3 JSON endpoints at:
//   - GET <basePath>/docs          -> 301 redirect to <basePath>/docs/
//   - GET <basePath>/docs/         -> Swagger UI HTML
//   - GET <basePath>/docs/openapi.json -> OpenAPI 3.0.3 JSON spec
//   - GET /api-docs/               -> Swagger UI HTML (local dev alias)
func RegisterSwaggerRoutes(r chi.Router, basePath, title, version string, paths map[string]any) {
	bp := "/" + strings.Trim(strings.TrimSpace(basePath), "/")
	if bp == "/" {
		bp = ""
	}
	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":   title,
			"version": version,
		},
		"servers": []map[string]string{
			{"url": "/"},
		},
		"paths": paths,
	}

	specHandler := func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, spec)
	}
	uiHTML := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>%s — Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      SwaggerUIBundle({ url: "%s/docs/openapi.json", dom_id: "#swagger-ui" });
    };
  </script>
</body>
</html>`, title, bp)

	uiHandler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(uiHTML))
	}

	docsPrefix := bp + "/docs"
	r.Get(docsPrefix, func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, docsPrefix+"/", http.StatusMovedPermanently)
	})
	r.Get(docsPrefix+"/", uiHandler)
	r.Get(docsPrefix+"/openapi.json", specHandler)

	r.Get("/api-docs", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "/api-docs/", http.StatusMovedPermanently)
	})
	r.Get("/api-docs/", uiHandler)
}
