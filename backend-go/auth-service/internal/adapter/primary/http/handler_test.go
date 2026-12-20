package httpadapter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/security"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAuthSvc struct {
	port.AuthService
	promoted string
}

func (s *stubAuthSvc) PromoteToAdmin(_ context.Context, email string) error {
	s.promoted = email
	return nil
}

func (s *stubAuthSvc) Login(_ context.Context, _ string, _ string, _ domain.SessionMetadata) (*domain.AuthResult, error) {
	return nil, domain.ErrAccountLocked
}

func TestHTTPHandler_LockoutAndAdminRBAC(t *testing.T) {
	jwtSvc, err := security.NewJWTService("dGhpc2lzYXNlY3JldGtleWZvcmp3dHRva2VudmFsaWRhdGlvbmZpbnRlY2h3YWxsZXQ=", time.Hour, time.Hour)
	require.NoError(t, err)

	stub := &stubAuthSvc{}
	r := chi.NewRouter()
	NewHandler(stub, jwtSvc, nil, "http://localhost").RegisterRoutes(r)

	// 1. Account locked returns HTTP 429 Too Many Requests
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"email":"a@b.com","password":"x"}`)))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// 2. promote-admin rejects USER role with 403
	userTok, err := jwtSvc.GenerateAccessToken(port.AccessTokenClaims{UserID: 2, Email: "u@b.com", Role: "USER"})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPut, "/auth/promote-admin", strings.NewReader(`{"email":"u@b.com"}`))
	req.Header.Set("Authorization", "Bearer "+userTok)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 3. promote-admin accepts ADMIN role with 200
	adminTok, err := jwtSvc.GenerateAccessToken(port.AccessTokenClaims{UserID: 1, Email: "admin@b.com", Role: "ADMIN"})
	require.NoError(t, err)
	req = httptest.NewRequest(http.MethodPut, "/auth/promote-admin", strings.NewReader(`{"email":"u@b.com"}`))
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "u@b.com", stub.promoted)
}
