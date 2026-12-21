package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterSwaggerRoutes(t *testing.T) {
	r := chi.NewRouter()
	RegisterSwaggerRoutes(r, "/users", "User Service API", "1.1.1", map[string]any{
		"/users/health": map[string]any{"get": map[string]any{"summary": "Health"}},
	})

	t.Run("GET /users/docs/ returns Swagger UI HTML", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/docs/", nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "User Service API")
		assert.Contains(t, rec.Body.String(), "/users/docs/openapi.json")
	})

	t.Run("GET /users/docs/openapi.json returns OpenAPI 3.0.3", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/docs/openapi.json", nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		var spec map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &spec))
		assert.Equal(t, "3.0.3", spec["openapi"])
	})

	t.Run("GET /users/docs redirects to trailing slash", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/docs", nil))
		assert.Equal(t, http.StatusMovedPermanently, rec.Code)
	})
}
