package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteErrorFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusBadRequest, "Saldo insuficiente")

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "Saldo insuficiente", resp.Message)
	assert.Equal(t, "Bad Request", resp.Error)
}

func TestDecodeStrictJSONRejectsUnknownFields(t *testing.T) {
	type payload struct {
		Amount float64 `json:"amount"`
	}

	req := httptest.NewRequest(http.MethodPost, "/transfer", strings.NewReader(`{"amount":100,"unknownField":true}`))
	var dst payload
	err := DecodeStrictJSON(req, &dst)
	require.Error(t, err)
}

func TestJWTAuthAndRoleMiddleware(t *testing.T) {
	secret := "test-secret-key-for-unit-tests"
	verifier, err := NewJWTVerifier(secret)
	require.NoError(t, err)

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, UserClaims{
		UserID: 42,
		Email:  "admin@fintech.com",
		Role:   "ADMIN",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(secret))
	require.NoError(t, err)

	handler := JWTAuthMiddleware(verifier, nil)(RequireRoleMiddleware("ADMIN")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := UserClaimsFromContext(r.Context())
		require.True(t, ok)
		WriteJSON(w, http.StatusOK, map[string]any{"userId": claims.UserID, "role": claims.Role})
	})))

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	// Non-admin role must receive 403 Forbidden
	userToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, UserClaims{
		UserID: 7,
		Email:  "user@fintech.com",
		Role:   "USER",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(secret))
	require.NoError(t, err)

	reqUser := httptest.NewRequest(http.MethodGet, "/admin", nil)
	reqUser.Header.Set("Authorization", "Bearer "+userToken)
	recUser := httptest.NewRecorder()
	handler.ServeHTTP(recUser, reqUser)

	assert.Equal(t, http.StatusForbidden, recUser.Code)
}

func TestCorrelationIDMiddleware(t *testing.T) {
	handler := CorrelationIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cid := CorrelationIDFromContext(r.Context())
		WriteJSON(w, http.StatusOK, map[string]string{"cid": cid})
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Correlation-Id", "corr-123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, "corr-123", rec.Header().Get("X-Correlation-Id"))
	assert.Contains(t, rec.Body.String(), "corr-123")
}
