package httpx

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

const userClaimsKey = contextKey("jwt_user_claims")

// UserClaims represents the authenticated JWT payload shared across FinTech Wallet services.
type UserClaims struct {
	UserID int64  `json:"userId"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// TokenBlacklistChecker optionally checks whether an access token has been revoked in Redis.
type TokenBlacklistChecker interface {
	IsBlacklisted(ctx context.Context, token string) (bool, error)
}

// JWTVerifier validates HMAC-SHA256 JWT access tokens.
type JWTVerifier struct {
	secret []byte
}

// NewJWTVerifier constructs a JWTVerifier with the shared HMAC secret.
func NewJWTVerifier(secret string) (*JWTVerifier, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	return &JWTVerifier{secret: []byte(secret)}, nil
}

// NewJWTVerifierFromBase64 decodes a base64-encoded HMAC secret (matching auth-service/NestJS parity),
// falling back to raw bytes when the input is not valid base64.
func NewJWTVerifierFromBase64(secret string) (*JWTVerifier, error) {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) > 0 {
		return &JWTVerifier{secret: decoded}, nil
	}
	return &JWTVerifier{secret: []byte(trimmed)}, nil
}

// Verify parses and validates an HS256 JWT token string.
func (v *JWTVerifier) Verify(tokenString string) (*UserClaims, error) {
	claims := &UserClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return v.secret, nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid or expired token")
	}
	return claims, nil
}

// UserClaimsFromContext returns authenticated JWT claims stored by JWTAuthMiddleware.
func UserClaimsFromContext(ctx context.Context) (*UserClaims, bool) {
	claims, ok := ctx.Value(userClaimsKey).(*UserClaims)
	return claims, ok && claims != nil
}

// JWTAuthMiddleware enforces Bearer JWT authentication and optional blacklist verification.
func JWTAuthMiddleware(verifier *JWTVerifier, blacklist TokenBlacklistChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				WriteError(w, http.StatusUnauthorized, "Missing or invalid Authorization header")
				return
			}
			rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			if rawToken == "" {
				WriteError(w, http.StatusUnauthorized, "Missing bearer token")
				return
			}

			if blacklist != nil {
				revoked, err := blacklist.IsBlacklisted(r.Context(), rawToken)
				if err == nil && revoked {
					WriteError(w, http.StatusUnauthorized, "Token has been revoked")
					return
				}
			}

			claims, err := verifier.Verify(rawToken)
			if err != nil {
				WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), userClaimsKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoleMiddleware restricts access to callers holding one of the allowed roles (e.g. ADMIN).
func RequireRoleMiddleware(allowedRoles ...string) func(http.Handler) http.Handler {
	roleSet := make(map[string]struct{}, len(allowedRoles))
	for _, role := range allowedRoles {
		roleSet[strings.ToUpper(role)] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := UserClaimsFromContext(r.Context())
			if !ok {
				WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			if _, allowed := roleSet[strings.ToUpper(claims.Role)]; !allowed {
				WriteError(w, http.StatusForbidden, "Insufficient permissions")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
