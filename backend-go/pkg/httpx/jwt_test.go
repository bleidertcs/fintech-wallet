package httpx

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJWTVerifierFromBase64AndRoleMiddleware(t *testing.T) {
	rawSecret := []byte("super-secret-signing-key-32bytes")
	b64Secret := base64.StdEncoding.EncodeToString(rawSecret)

	verifier, err := NewJWTVerifierFromBase64(b64Secret)
	require.NoError(t, err)

	makeToken := func(role string) string {
		claims := UserClaims{
			UserID: 42,
			Email:  "alice@example.com",
			Role:   role,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		signed, err := tok.SignedString(rawSecret)
		require.NoError(t, err)
		return signed
	}

	protected := JWTAuthMiddleware(verifier, nil)(
		RequireRoleMiddleware("ADMIN")(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				claims, ok := UserClaimsFromContext(r.Context())
				require.True(t, ok)
				WriteJSON(w, http.StatusOK, map[string]any{"userId": claims.UserID})
			}),
		),
	)

	t.Run("missing header returns 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("USER role returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.Header.Set("Authorization", "Bearer "+makeToken("USER"))
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("ADMIN role returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.Header.Set("Authorization", "Bearer "+makeToken("ADMIN"))
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
