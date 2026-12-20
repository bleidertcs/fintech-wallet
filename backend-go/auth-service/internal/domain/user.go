package domain

import "errors"

var (
	// ErrUserNotFound indicates the requested auth user does not exist.
	ErrUserNotFound = errors.New("User not found")
	// ErrEmailAlreadyRegistered indicates duplicate email on registration.
	ErrEmailAlreadyRegistered = errors.New("Email already registered")
	// ErrInvalidCredentials indicates wrong email or password.
	ErrInvalidCredentials = errors.New("Invalid credentials")
	// ErrAccountLocked indicates brute-force lockout is active (HTTP 429).
	ErrAccountLocked = errors.New("Too many failed login attempts. Account locked for 15 minutes.")
	// ErrInvalidToken indicates malformed or expired access/refresh token.
	ErrInvalidToken = errors.New("Invalid or expired refresh token")
	// ErrRefreshFamilyRevoked indicates refresh token family was revoked.
	ErrRefreshFamilyRevoked = errors.New("Refresh token family has been revoked")
	// ErrRefreshTokenReuse indicates a previously rotated refresh token was replayed.
	ErrRefreshTokenReuse = errors.New("Refresh token reuse detected; session revoked")
	// ErrInvalidVerificationToken indicates an unknown email verification token.
	ErrInvalidVerificationToken = errors.New("Token de verificacion invalido")
	// ErrEmailAlreadyVerified indicates resend verification was requested on a verified account.
	ErrEmailAlreadyVerified = errors.New("El email ya esta verificado")
	// ErrTotpNotEnabled indicates 2FA verification attempted without 2FA configured.
	ErrTotpNotEnabled = errors.New("2FA is not enabled for this user")
	// ErrTotpSetupRequired indicates enable-totp was called before setup-totp.
	ErrTotpSetupRequired = errors.New("Setup 2FA first")
	// ErrInvalidTotpCode indicates wrong TOTP 6-digit code.
	ErrInvalidTotpCode = errors.New("Codigo 2FA invalido")
	// ErrWrongPassword indicates old password mismatch during change-password.
	ErrWrongPassword = errors.New("Contrasena actual incorrecta")
)

// User is the core identity entity stored in authdb.users.
type User struct {
	ID                int64
	Email             string
	Password          string
	Role              string
	Verified          bool
	VerificationToken *string
	TotpSecret        *string
	TotpEnabled       bool
}

// SessionMetadata captures caller IP and User-Agent for session tracking and alerts.
type SessionMetadata struct {
	IP        string
	UserAgent string
}

// RefreshTokenRecord represents a stored refresh token entry in Redis.
type RefreshTokenRecord struct {
	UserID    string `json:"userId"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	FamilyID  string `json:"familyId"`
	SessionID string `json:"sessionId"`
	Used      bool   `json:"used"`
}

// ActiveSessionRecord represents an active user session stored in Redis.
type ActiveSessionRecord struct {
	SessionID    string `json:"sessionId"`
	FamilyID     string `json:"familyId"`
	UserAgent    string `json:"userAgent"`
	IP           string `json:"ip"`
	CreatedAt    string `json:"createdAt"`
	LastActiveAt string `json:"lastActiveAt"`
}

// SecurityAlertEvent represents a Kafka auth_security_alert payload.
type SecurityAlertEvent struct {
	Type       string `json:"type"`
	Email      string `json:"email"`
	UserID     string `json:"userId,omitempty"`
	IP         string `json:"ip,omitempty"`
	UserAgent  string `json:"userAgent,omitempty"`
	OccurredAt string `json:"occurredAt"`
	Details    string `json:"details"`
}

// AuthResult is returned from login, verify-totp, and refresh flows.
type AuthResult struct {
	Token        string
	RefreshToken string
	SessionID    string
	User         *User
	RequiresTotp bool
}

// TotpSetupResult is returned when setting up 2FA TOTP.
type TotpSetupResult struct {
	Secret     string
	OtpAuthURI string
	QRCodeURL  string
}
