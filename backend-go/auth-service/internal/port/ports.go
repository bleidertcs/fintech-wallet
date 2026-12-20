package port

import (
	"context"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
)

// AccessTokenClaims represents decoded access token claims.
type AccessTokenClaims struct {
	UserID int64
	Email  string
	Role   string
}

// RefreshTokenClaims represents decoded refresh token claims.
type RefreshTokenClaims struct {
	UserID    int64
	Email     string
	Role      string
	JTI       string
	FamilyID  string
	SessionID string
}

// AuthService is the primary inbound port for auth-service.
type AuthService interface {
	Register(ctx context.Context, email, password, name string) (*domain.User, error)
	Login(ctx context.Context, email, password string, meta domain.SessionMetadata) (*domain.AuthResult, error)
	CompleteTotpLogin(ctx context.Context, email, code string, meta domain.SessionMetadata) (*domain.AuthResult, error)
	RefreshSession(ctx context.Context, refreshToken string, meta domain.SessionMetadata) (*domain.AuthResult, error)
	ListSessions(ctx context.Context, userID int64) ([]domain.ActiveSessionRecord, error)
	RevokeSession(ctx context.Context, userID int64, sessionID string) (bool, error)
	Logout(ctx context.Context, accessToken string, userID int64, sessionID string) error
	VerifyEmail(ctx context.Context, token string) error
	GetMe(ctx context.Context, userID int64) (*domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	SetupTotp(ctx context.Context, userID int64) (*domain.TotpSetupResult, error)
	EnableTotp(ctx context.Context, userID int64, code string) error
	DisableTotp(ctx context.Context, userID int64) error
	ResendVerification(ctx context.Context, email string) error
	ChangePassword(ctx context.Context, email, oldPassword, newPassword string) error
	PromoteToAdmin(ctx context.Context, email string) error
}

// UserRepository persists auth credentials in authdb.users.
type UserRepository interface {
	FindByID(ctx context.Context, id int64) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByVerificationToken(ctx context.Context, token string) (*domain.User, error)
	Save(ctx context.Context, user *domain.User) (*domain.User, error)
	Update(ctx context.Context, user *domain.User) (*domain.User, error)
}

// TokenService signs and verifies JWT access and refresh tokens.
type TokenService interface {
	GenerateAccessToken(claims AccessTokenClaims) (string, error)
	VerifyAccessToken(token string) (*AccessTokenClaims, error)
	GenerateRefreshToken(claims RefreshTokenClaims) (string, error)
	VerifyRefreshToken(token string) (*RefreshTokenClaims, error)
}

// CacheService stores token blacklists, lockout counters, refresh records, and active sessions.
type CacheService interface {
	AddToBlacklist(ctx context.Context, token string, ttl time.Duration) error
	IsBlacklisted(ctx context.Context, token string) (bool, error)
	IncrementLoginAttempts(ctx context.Context, email string, window time.Duration) (int64, error)
	ResetLoginAttempts(ctx context.Context, email string) error
	LockAccount(ctx context.Context, email string, ttl time.Duration) error
	GetAccountLockTTL(ctx context.Context, email string) (time.Duration, error)
	StoreRefreshToken(ctx context.Context, jti string, record domain.RefreshTokenRecord, ttl time.Duration) error
	GetRefreshToken(ctx context.Context, jti string) (*domain.RefreshTokenRecord, error)
	MarkRefreshTokenUsed(ctx context.Context, jti string, ttl time.Duration) error
	RevokeRefreshFamily(ctx context.Context, familyID string, ttl time.Duration) error
	IsRefreshFamilyRevoked(ctx context.Context, familyID string) (bool, error)
	SaveSession(ctx context.Context, userID string, session domain.ActiveSessionRecord, ttl time.Duration) error
	GetUserSessions(ctx context.Context, userID string) ([]domain.ActiveSessionRecord, error)
	RevokeSession(ctx context.Context, userID, sessionID string) (string, error)
}

// EmailService sends verification emails via SMTP.
type EmailService interface {
	SendVerificationEmail(ctx context.Context, to, token string) error
}

// UserProfileClient provisions initial user financial profiles via gRPC in user-service.
type UserProfileClient interface {
	CreateUserProfile(ctx context.Context, userID int64, name, email string) error
}

// SecurityAlertPublisher publishes brute-force / token-reuse alerts to Kafka.
type SecurityAlertPublisher interface {
	PublishSecurityAlert(ctx context.Context, event domain.SecurityAlertEvent) error
}

// TotpService generates and validates RFC 6238 TOTP secrets and QR code PNG data URLs.
type TotpService interface {
	GenerateSecret() (string, error)
	BuildOtpAuthURI(secret, email string) string
	GenerateQRCodeDataURL(otpAuthURI string) (string, error)
	VerifyCode(secret, code string) bool
}
