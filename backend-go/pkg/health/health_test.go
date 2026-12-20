package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

func TestHealthRoutes(t *testing.T) {
	r := chi.NewRouter()
	h := NewHandler("user-service", "1.1.1", func(ctx context.Context) error { return nil })
	h.RegisterRoutes(r)

	for _, path := range []string{"/health/live", "/health/ready", "/health/startup"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code, "path=%s", path)
		assert.Contains(t, rec.Body.String(), `"status":"ok"`)
	}
}

func TestReadinessFailureReturns503(t *testing.T) {
	r := chi.NewRouter()
	h := NewHandler("user-service", "1.1.1", func(ctx context.Context) error {
		return errors.New("connection refused")
	})
	h.RegisterRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"error"`)
}
