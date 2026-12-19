package security

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/golang-jwt/jwt/v5"
)

var _ port.TokenService = (*JWTService)(nil)

type jwtClaims struct {
	UserID    string `json:"userId"`
	Role      string `json:"role"`
	Type      string `json:"type"`
	JTI       string `json:"jti,omitempty"`
	FamilyID  string `json:"familyId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	jwt.RegisteredClaims
}

// JWTService implements HS256 JWT issuance and verification compatible with NestJS JwtUtil.
type JWTService struct {
	secretKey  []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// NewJWTService decodes rawSecret as base64 (falling back to raw UTF-8) for parity with NestJS.
func NewJWTService(rawSecret string, accessTTL, refreshTTL time.Duration) (*JWTService, error) {
	if strings.TrimSpace(rawSecret) == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	key, err := base64.StdEncoding.DecodeString(rawSecret)
	if err != nil || len(key) == 0 {
		key = []byte(rawSecret)
	}
	return &JWTService{
		secretKey:  key,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}, nil
}

func (j *JWTService) GenerateAccessToken(claims port.AccessTokenClaims) (string, error) {
	now := time.Now().UTC()
	c := jwtClaims{
		UserID: strconv.FormatInt(claims.UserID, 10),
		Role:   claims.Role,
		Type:   "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   claims.Email,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.accessTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(j.secretKey)
}

func (j *JWTService) VerifyAccessToken(tokenString string) (*port.AccessTokenClaims, error) {
	c, err := j.parse(tokenString)
	if err != nil || c.Type == "refresh" {
		return nil, errors.New("invalid access token")
	}
	userID, _ := strconv.ParseInt(c.UserID, 10, 64)
	role := c.Role
	if role == "" {
		role = "USER"
	}
	return &port.AccessTokenClaims{
		UserID: userID,
		Email:  c.Subject,
		Role:   role,
	}, nil
}

func (j *JWTService) GenerateRefreshToken(claims port.RefreshTokenClaims) (string, error) {
	now := time.Now().UTC()
	c := jwtClaims{
		UserID:    strconv.FormatInt(claims.UserID, 10),
		Role:      claims.Role,
		Type:      "refresh",
		JTI:       claims.JTI,
		FamilyID:  claims.FamilyID,
		SessionID: claims.SessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   claims.Email,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.refreshTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(j.secretKey)
}

func (j *JWTService) VerifyRefreshToken(tokenString string) (*port.RefreshTokenClaims, error) {
	c, err := j.parse(tokenString)
	if err != nil || c.Type != "refresh" || c.JTI == "" || c.FamilyID == "" || c.SessionID == "" {
		return nil, errors.New("invalid refresh token")
	}
	userID, _ := strconv.ParseInt(c.UserID, 10, 64)
	role := c.Role
	if role == "" {
		role = "USER"
	}
	return &port.RefreshTokenClaims{
		UserID:    userID,
		Email:     c.Subject,
		Role:      role,
		JTI:       c.JTI,
		FamilyID:  c.FamilyID,
		SessionID: c.SessionID,
	}, nil
}

func (j *JWTService) parse(tokenString string) (*jwtClaims, error) {
	c := &jwtClaims{}
	tok, err := jwt.ParseWithClaims(tokenString, c, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return j.secretKey, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	return c, nil
}
