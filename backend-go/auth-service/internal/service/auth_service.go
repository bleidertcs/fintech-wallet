package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	maxFailedLoginAttempts = 5
	lockoutWindow          = 15 * time.Minute
	refreshTokenTTL        = 7 * 24 * time.Hour
	accessBlacklistTTL     = 1 * time.Hour
)

var _ port.AuthService = (*AuthService)(nil)

// AuthService orchestrates identity, session rotation, 2FA, and brute-force protection.
type AuthService struct {
	users      port.UserRepository
	tokens     port.TokenService
	cache      port.CacheService
	email      port.EmailService
	profiles   port.UserProfileClient
	alerts     port.SecurityAlertPublisher
	totp       port.TotpService
	logger     *slog.Logger
	bcryptCost int
}

// NewAuthService constructs an AuthService with injected hexagonal ports.
func NewAuthService(
	users port.UserRepository,
	tokens port.TokenService,
	cache port.CacheService,
	email port.EmailService,
	profiles port.UserProfileClient,
	alerts port.SecurityAlertPublisher,
	totp port.TotpService,
	logger *slog.Logger,
) *AuthService {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthService{
		users:      users,
		tokens:     tokens,
		cache:      cache,
		email:      email,
		profiles:   profiles,
		alerts:     alerts,
		totp:       totp,
		logger:     logger,
		bcryptCost: 10,
	}
}

func (s *AuthService) issueSessionTokens(ctx context.Context, user *domain.User, meta domain.SessionMetadata, existingSessionID, existingFamilyID string) (token, refreshToken, sessionID string, err error) {
	sessionID = existingSessionID
	if sessionID == "" {
		sessionID = uuid.NewString()
	}
	familyID := existingFamilyID
	if familyID == "" {
		familyID = uuid.NewString()
	}
	jti := uuid.NewString()
	nowISO := time.Now().UTC().Format(time.RFC3339)

	token, err = s.tokens.GenerateAccessToken(port.AccessTokenClaims{
		UserID: user.ID,
		Email:  user.Email,
		Role:   user.Role,
	})
	if err != nil {
		return "", "", "", fmt.Errorf("generating access token: %w", err)
	}

	refreshToken, err = s.tokens.GenerateRefreshToken(port.RefreshTokenClaims{
		UserID:    user.ID,
		Email:     user.Email,
		Role:      user.Role,
		JTI:       jti,
		FamilyID:  familyID,
		SessionID: sessionID,
	})
	if err != nil {
		return "", "", "", fmt.Errorf("generating refresh token: %w", err)
	}

	userIDStr := strconv.FormatInt(user.ID, 10)
	if s.cache != nil {
		_ = s.cache.StoreRefreshToken(ctx, jti, domain.RefreshTokenRecord{
			UserID:    userIDStr,
			Email:     user.Email,
			Role:      user.Role,
			FamilyID:  familyID,
			SessionID: sessionID,
			Used:      false,
		}, refreshTokenTTL)

		createdAt := nowISO
		ua := meta.UserAgent
		ip := meta.IP
		if existingSessionID != "" {
			if sessions, err := s.cache.GetUserSessions(ctx, userIDStr); err == nil {
				for _, prev := range sessions {
					if prev.SessionID == sessionID {
						if prev.CreatedAt != "" {
							createdAt = prev.CreatedAt
						}
						if ua == "" {
							ua = prev.UserAgent
						}
						if ip == "" {
							ip = prev.IP
						}
						break
					}
				}
			}
		}
		if ua == "" {
			ua = "Unknown"
		}
		if ip == "" {
			ip = "Unknown"
		}

		_ = s.cache.SaveSession(ctx, userIDStr, domain.ActiveSessionRecord{
			SessionID:    sessionID,
			FamilyID:     familyID,
			UserAgent:    ua,
			IP:           ip,
			CreatedAt:    createdAt,
			LastActiveAt: nowISO,
		}, refreshTokenTTL)
	}

	return token, refreshToken, sessionID, nil
}

func (s *AuthService) handleFailedLogin(ctx context.Context, normalizedEmail string, user *domain.User, meta domain.SessionMetadata) error {
	var attempts int64
	if s.cache != nil {
		attempts, _ = s.cache.IncrementLoginAttempts(ctx, normalizedEmail, lockoutWindow)
	}
	if attempts >= maxFailedLoginAttempts {
		if s.cache != nil {
			_ = s.cache.LockAccount(ctx, normalizedEmail, lockoutWindow)
		}
		if s.alerts != nil {
			userIDStr := ""
			if user != nil {
				userIDStr = strconv.FormatInt(user.ID, 10)
			}
			_ = s.alerts.PublishSecurityAlert(ctx, domain.SecurityAlertEvent{
				Type:       "ACCOUNT_LOCKED_BRUTE_FORCE",
				Email:      normalizedEmail,
				UserID:     userIDStr,
				IP:         meta.IP,
				UserAgent:  meta.UserAgent,
				OccurredAt: time.Now().UTC().Format(time.RFC3339),
				Details:    fmt.Sprintf("Account temporarily locked after %d failed login attempts", attempts),
			})
		}
		return domain.ErrAccountLocked
	}
	return domain.ErrInvalidCredentials
}

func (s *AuthService) Register(ctx context.Context, email, password, name string) (*domain.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	if existing, err := s.users.FindByEmail(ctx, normalized); err == nil && existing != nil {
		return nil, domain.ErrEmailAlreadyRegistered
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), s.bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hashing password: %w", err)
	}

	verifToken := uuid.NewString()
	saved, err := s.users.Save(ctx, &domain.User{
		Email:             normalized,
		Password:          string(hashed),
		Role:              "USER",
		Verified:          false,
		VerificationToken: &verifToken,
		TotpEnabled:       false,
	})
	if err != nil {
		return nil, fmt.Errorf("saving user: %w", err)
	}

	if s.email != nil {
		if err := s.email.SendVerificationEmail(ctx, saved.Email, verifToken); err != nil {
			s.logger.WarnContext(ctx, "failed to send verification email", "email", saved.Email, "error", err)
		}
	}

	if s.profiles != nil && saved.ID > 0 {
		if err := s.profiles.CreateUserProfile(ctx, saved.ID, name, saved.Email); err != nil {
			s.logger.WarnContext(ctx, "failed to provision user profile via gRPC", "email", saved.Email, "error", err)
		}
	}

	return saved, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string, meta domain.SessionMetadata) (*domain.AuthResult, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	if s.cache != nil {
		if ttl, err := s.cache.GetAccountLockTTL(ctx, normalized); err == nil && ttl > 0 {
			return nil, domain.ErrAccountLocked
		}
	}

	user, err := s.users.FindByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, s.handleFailedLogin(ctx, normalized, nil, meta)
		}
		return nil, fmt.Errorf("looking up user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, s.handleFailedLogin(ctx, normalized, user, meta)
	}

	if s.cache != nil {
		_ = s.cache.ResetLoginAttempts(ctx, normalized)
	}

	if user.TotpEnabled {
		return &domain.AuthResult{
			User:         user,
			RequiresTotp: true,
		}, nil
	}

	token, refreshToken, sessionID, err := s.issueSessionTokens(ctx, user, meta, "", "")
	if err != nil {
		return nil, err
	}

	return &domain.AuthResult{
		Token:        token,
		RefreshToken: refreshToken,
		SessionID:    sessionID,
		User:         user,
	}, nil
}

func (s *AuthService) CompleteTotpLogin(ctx context.Context, email, code string, meta domain.SessionMetadata) (*domain.AuthResult, error) {
	user, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user.TotpSecret == nil || *user.TotpSecret == "" {
		return nil, domain.ErrTotpNotEnabled
	}
	if s.totp == nil || !s.totp.VerifyCode(*user.TotpSecret, code) {
		return nil, domain.ErrInvalidTotpCode
	}

	token, refreshToken, sessionID, err := s.issueSessionTokens(ctx, user, meta, "", "")
	if err != nil {
		return nil, err
	}

	return &domain.AuthResult{
		Token:        token,
		RefreshToken: refreshToken,
		SessionID:    sessionID,
		User:         user,
	}, nil
}

func (s *AuthService) RefreshSession(ctx context.Context, refreshToken string, meta domain.SessionMetadata) (*domain.AuthResult, error) {
	claims, err := s.tokens.VerifyRefreshToken(refreshToken)
	if err != nil || claims == nil {
		return nil, domain.ErrInvalidToken
	}

	if s.cache != nil {
		if revoked, _ := s.cache.IsRefreshFamilyRevoked(ctx, claims.FamilyID); revoked {
			return nil, domain.ErrRefreshFamilyRevoked
		}

		stored, _ := s.cache.GetRefreshToken(ctx, claims.JTI)
		if stored == nil || stored.Used {
			_ = s.cache.RevokeRefreshFamily(ctx, claims.FamilyID, refreshTokenTTL)
			_, _ = s.cache.RevokeSession(ctx, strconv.FormatInt(claims.UserID, 10), claims.SessionID)
			if s.alerts != nil {
				_ = s.alerts.PublishSecurityAlert(ctx, domain.SecurityAlertEvent{
					Type:       "REFRESH_TOKEN_REUSE_DETECTED",
					Email:      claims.Email,
					UserID:     strconv.FormatInt(claims.UserID, 10),
					IP:         meta.IP,
					UserAgent:  meta.UserAgent,
					OccurredAt: time.Now().UTC().Format(time.RFC3339),
					Details:    fmt.Sprintf("Refresh token reuse detected for session %s", claims.SessionID),
				})
			}
			return nil, domain.ErrRefreshTokenReuse
		}

		_ = s.cache.MarkRefreshTokenUsed(ctx, claims.JTI, refreshTokenTTL)
	}

	user, err := s.GetMe(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}

	token, newRefresh, sessionID, err := s.issueSessionTokens(ctx, user, meta, claims.SessionID, claims.FamilyID)
	if err != nil {
		return nil, err
	}

	return &domain.AuthResult{
		Token:        token,
		RefreshToken: newRefresh,
		SessionID:    sessionID,
		User:         user,
	}, nil
}

func (s *AuthService) ListSessions(ctx context.Context, userID int64) ([]domain.ActiveSessionRecord, error) {
	if s.cache == nil {
		return make([]domain.ActiveSessionRecord, 0), nil
	}
	sessions, err := s.cache.GetUserSessions(ctx, strconv.FormatInt(userID, 10))
	if err != nil {
		return make([]domain.ActiveSessionRecord, 0), nil
	}
	if sessions == nil {
		return make([]domain.ActiveSessionRecord, 0), nil
	}
	return sessions, nil
}

func (s *AuthService) RevokeSession(ctx context.Context, userID int64, sessionID string) (bool, error) {
	if s.cache == nil {
		return false, nil
	}
	familyID, err := s.cache.RevokeSession(ctx, strconv.FormatInt(userID, 10), sessionID)
	if err != nil || familyID == "" {
		return false, nil
	}
	_ = s.cache.RevokeRefreshFamily(ctx, familyID, refreshTokenTTL)
	return true, nil
}

func (s *AuthService) Logout(ctx context.Context, accessToken string, userID int64, sessionID string) error {
	if accessToken != "" && s.cache != nil {
		_ = s.cache.AddToBlacklist(ctx, accessToken, accessBlacklistTTL)
	}
	if userID > 0 && sessionID != "" {
		_, _ = s.RevokeSession(ctx, userID, sessionID)
	}
	return nil
}

func (s *AuthService) VerifyEmail(ctx context.Context, token string) error {
	user, err := s.users.FindByVerificationToken(ctx, token)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrInvalidVerificationToken
		}
		return err
	}
	user.Verified = true
	user.VerificationToken = nil
	_, err = s.users.Update(ctx, user)
	return err
}

func (s *AuthService) GetMe(ctx context.Context, userID int64) (*domain.User, error) {
	return s.users.FindByID(ctx, userID)
}

func (s *AuthService) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return s.users.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
}

func (s *AuthService) SetupTotp(ctx context.Context, userID int64) (*domain.TotpSetupResult, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	secret, err := s.totp.GenerateSecret()
	if err != nil {
		return nil, fmt.Errorf("generating totp secret: %w", err)
	}
	user.TotpSecret = &secret
	user.TotpEnabled = true
	if _, err := s.users.Update(ctx, user); err != nil {
		return nil, err
	}

	uri := s.totp.BuildOtpAuthURI(secret, user.Email)
	qrURL, err := s.totp.GenerateQRCodeDataURL(uri)
	if err != nil {
		return nil, fmt.Errorf("generating totp qr code: %w", err)
	}
	return &domain.TotpSetupResult{
		Secret:     secret,
		OtpAuthURI: uri,
		QRCodeURL:  qrURL,
	}, nil
}

func (s *AuthService) EnableTotp(ctx context.Context, userID int64, code string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.TotpSecret == nil || *user.TotpSecret == "" {
		return domain.ErrTotpSetupRequired
	}
	if !s.totp.VerifyCode(*user.TotpSecret, code) {
		return domain.ErrInvalidTotpCode
	}
	user.TotpEnabled = true
	_, err = s.users.Update(ctx, user)
	return err
}

func (s *AuthService) DisableTotp(ctx context.Context, userID int64) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	user.TotpEnabled = false
	user.TotpSecret = nil
	_, err = s.users.Update(ctx, user)
	return err
}

func (s *AuthService) ResendVerification(ctx context.Context, email string) error {
	user, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		return err
	}
	if user.Verified {
		return domain.ErrEmailAlreadyVerified
	}
	token := uuid.NewString()
	user.VerificationToken = &token
	if _, err := s.users.Update(ctx, user); err != nil {
		return err
	}
	if s.email != nil {
		_ = s.email.SendVerificationEmail(ctx, user.Email, token)
	}
	return nil
}

func (s *AuthService) ChangePassword(ctx context.Context, email, oldPassword, newPassword string) error {
	user, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(oldPassword)); err != nil {
		return domain.ErrWrongPassword
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), s.bcryptCost)
	if err != nil {
		return fmt.Errorf("hashing new password: %w", err)
	}
	user.Password = string(hashed)
	_, err = s.users.Update(ctx, user)
	return err
}

func (s *AuthService) PromoteToAdmin(ctx context.Context, email string) error {
	user, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		return err
	}
	user.Role = "ADMIN"
	_, err = s.users.Update(ctx, user)
	return err
}
