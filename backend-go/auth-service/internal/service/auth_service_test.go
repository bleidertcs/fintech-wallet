package service

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/security"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memUserRepo struct {
	mu     sync.Mutex
	nextID int64
	byID   map[int64]*domain.User
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{nextID: 1, byID: make(map[int64]*domain.User)}
}

func (r *memUserRepo) FindByID(_ context.Context, id int64) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	c := *u
	return &c, nil
}

func (r *memUserRepo) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email))
	for _, u := range r.byID {
		if strings.ToLower(u.Email) == key {
			c := *u
			return &c, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (r *memUserRepo) FindByVerificationToken(_ context.Context, token string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.byID {
		if u.VerificationToken != nil && *u.VerificationToken == token {
			c := *u
			return &c, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (r *memUserRepo) Save(_ context.Context, user *domain.User) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := *user
	c.ID = r.nextID
	r.nextID++
	r.byID[c.ID] = &c
	out := c
	return &out, nil
}

func (r *memUserRepo) Update(_ context.Context, user *domain.User) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := *user
	r.byID[c.ID] = &c
	out := c
	return &out, nil
}

type memCache struct {
	mu             sync.Mutex
	blacklist      map[string]bool
	attempts       map[string]int64
	locked         map[string]bool
	refreshRecords map[string]domain.RefreshTokenRecord
	revokedFamily  map[string]bool
	sessions       map[string]map[string]domain.ActiveSessionRecord
}

func newMemCache() *memCache {
	return &memCache{
		blacklist:      make(map[string]bool),
		attempts:       make(map[string]int64),
		locked:         make(map[string]bool),
		refreshRecords: make(map[string]domain.RefreshTokenRecord),
		revokedFamily:  make(map[string]bool),
		sessions:       make(map[string]map[string]domain.ActiveSessionRecord),
	}
}

func (c *memCache) AddToBlacklist(_ context.Context, token string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blacklist[token] = true
	return nil
}

func (c *memCache) IsBlacklisted(_ context.Context, token string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.blacklist[token], nil
}

func (c *memCache) IncrementLoginAttempts(_ context.Context, email string, _ time.Duration) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.attempts[email]++
	return c.attempts[email], nil
}

func (c *memCache) ResetLoginAttempts(_ context.Context, email string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.attempts, email)
	return nil
}

func (c *memCache) LockAccount(_ context.Context, email string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.locked[email] = true
	return nil
}

func (c *memCache) GetAccountLockTTL(_ context.Context, email string) (time.Duration, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.locked[email] {
		return 15 * time.Minute, nil
	}
	return 0, nil
}

func (c *memCache) StoreRefreshToken(_ context.Context, jti string, rec domain.RefreshTokenRecord, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refreshRecords[jti] = rec
	return nil
}

func (c *memCache) GetRefreshToken(_ context.Context, jti string) (*domain.RefreshTokenRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rec, ok := c.refreshRecords[jti]
	if !ok {
		return nil, nil
	}
	return &rec, nil
}

func (c *memCache) MarkRefreshTokenUsed(_ context.Context, jti string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if rec, ok := c.refreshRecords[jti]; ok {
		rec.Used = true
		c.refreshRecords[jti] = rec
	}
	return nil
}

func (c *memCache) RevokeRefreshFamily(_ context.Context, familyID string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.revokedFamily[familyID] = true
	return nil
}

func (c *memCache) IsRefreshFamilyRevoked(_ context.Context, familyID string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.revokedFamily[familyID], nil
}

func (c *memCache) SaveSession(_ context.Context, userID string, session domain.ActiveSessionRecord, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions[userID] == nil {
		c.sessions[userID] = make(map[string]domain.ActiveSessionRecord)
	}
	c.sessions[userID][session.SessionID] = session
	return nil
}

func (c *memCache) GetUserSessions(_ context.Context, userID string) ([]domain.ActiveSessionRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]domain.ActiveSessionRecord, 0, len(c.sessions[userID]))
	for _, s := range c.sessions[userID] {
		out = append(out, s)
	}
	return out, nil
}

func (c *memCache) RevokeSession(_ context.Context, userID, sessionID string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.sessions[userID][sessionID]
	delete(c.sessions[userID], sessionID)
	if !ok {
		return "", nil
	}
	return s.FamilyID, nil
}

type spyAlerts struct {
	events []domain.SecurityAlertEvent
}

func (a *spyAlerts) PublishSecurityAlert(_ context.Context, event domain.SecurityAlertEvent) error {
	a.events = append(a.events, event)
	return nil
}

type spyProfileClient struct {
	called int
	email  string
}

func (p *spyProfileClient) CreateUserProfile(_ context.Context, _ int64, _, email string) error {
	p.called++
	p.email = email
	return nil
}

type spyMailer struct {
	lastToken string
}

func (m *spyMailer) SendVerificationEmail(_ context.Context, _, token string) error {
	m.lastToken = token
	return nil
}

func newTestAuthService(t *testing.T) (*AuthService, *memCache, *spyAlerts, *spyProfileClient, *spyMailer) {
	t.Helper()
	repo := newMemUserRepo()
	cache := newMemCache()
	alerts := &spyAlerts{}
	profiles := &spyProfileClient{}
	mailer := &spyMailer{}
	jwtSvc, err := security.NewJWTService("dGhpc2lzYXNlY3JldGtleWZvcmp3dHRva2VudmFsaWRhdGlvbmZpbnRlY2h3YWxsZXQ=", time.Hour, 7*24*time.Hour)
	require.NoError(t, err)
	svc := NewAuthService(repo, jwtSvc, cache, mailer, profiles, alerts, security.NewTOTPService(), nil)
	svc.bcryptCost = 4 // fast for unit tests
	return svc, cache, alerts, profiles, mailer
}

func TestAuthService_RefreshRotationAndReuseDetection(t *testing.T) {
	svc, cache, alerts, profiles, mailer := newTestAuthService(t)
	ctx := context.Background()

	user, err := svc.Register(ctx, "Alice@Fintech.com", "StrongPass1!", "Alice")
	require.NoError(t, err)
	assert.Equal(t, 1, profiles.called)
	assert.NotEmpty(t, mailer.lastToken)

	// Login issues access token, refresh token, and active session
	loginRes, err := svc.Login(ctx, "alice@fintech.com", "StrongPass1!", domain.SessionMetadata{IP: "127.0.0.1", UserAgent: "go-test"})
	require.NoError(t, err)
	require.NotEmpty(t, loginRes.Token)
	require.NotEmpty(t, loginRes.RefreshToken)
	require.NotEmpty(t, loginRes.SessionID)

	sessions, err := svc.ListSessions(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)

	// First refresh rotates token successfully
	rotRes, err := svc.RefreshSession(ctx, loginRes.RefreshToken, domain.SessionMetadata{IP: "127.0.0.1", UserAgent: "go-test"})
	require.NoError(t, err)
	assert.NotEqual(t, loginRes.RefreshToken, rotRes.RefreshToken)
	assert.Equal(t, loginRes.SessionID, rotRes.SessionID)

	// Replaying the old refresh token MUST fail, revoke family & emit REFRESH_TOKEN_REUSE_DETECTED
	_, err = svc.RefreshSession(ctx, loginRes.RefreshToken, domain.SessionMetadata{IP: "10.0.0.9", UserAgent: "attacker"})
	require.ErrorIs(t, err, domain.ErrRefreshTokenReuse)
	require.Len(t, alerts.events, 1)
	assert.Equal(t, "REFRESH_TOKEN_REUSE_DETECTED", alerts.events[0].Type)

	// Subsequent use of rotated token must also fail because family is revoked
	_, err = svc.RefreshSession(ctx, rotRes.RefreshToken, domain.SessionMetadata{IP: "127.0.0.1", UserAgent: "go-test"})
	require.ErrorIs(t, err, domain.ErrRefreshFamilyRevoked)

	// Logout blacklists access token
	require.NoError(t, svc.Logout(ctx, rotRes.Token, user.ID, rotRes.SessionID))
	blacklisted, _ := cache.IsBlacklisted(ctx, rotRes.Token)
	assert.True(t, blacklisted)
}

func TestAuthService_BruteForceLockoutAndTotp(t *testing.T) {
	svc, _, alerts, _, _ := newTestAuthService(t)
	ctx := context.Background()

	user, err := svc.Register(ctx, "bob@fintech.com", "CorrectPass!", "Bob")
	require.NoError(t, err)

	// 4 failed attempts return ErrInvalidCredentials
	for i := range 4 {
		_, err := svc.Login(ctx, "bob@fintech.com", "wrong", domain.SessionMetadata{IP: "1.2.3.4", UserAgent: "ua"})
		assert.ErrorIs(t, err, domain.ErrInvalidCredentials, "attempt %d", i+1)
	}
	// 5th failed attempt locks account and emits Kafka alert
	_, err = svc.Login(ctx, "bob@fintech.com", "wrong", domain.SessionMetadata{IP: "1.2.3.4", UserAgent: "ua"})
	assert.ErrorIs(t, err, domain.ErrAccountLocked)
	require.Len(t, alerts.events, 1)
	assert.Equal(t, "ACCOUNT_LOCKED_BRUTE_FORCE", alerts.events[0].Type)

	// TOTP setup & verification
	setup, err := svc.SetupTotp(ctx, user.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, setup.Secret)
	assert.True(t, strings.HasPrefix(setup.QRCodeURL, "data:image/png;base64,"))

	code, err := totp.GenerateCodeCustom(setup.Secret, time.Now().UTC(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	require.NoError(t, err)
	assert.NoError(t, svc.EnableTotp(ctx, user.ID, code))

	// CompleteTotpLogin succeeds with valid TOTP code
	totpRes, err := svc.CompleteTotpLogin(ctx, "bob@fintech.com", code, domain.SessionMetadata{IP: "127.0.0.1", UserAgent: "ua"})
	require.NoError(t, err)
	assert.NotEmpty(t, totpRes.Token)
}

var _ port.UserRepository = (*memUserRepo)(nil)
