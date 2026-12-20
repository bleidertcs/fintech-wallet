package redisadapter

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/redis/go-redis/v9"
)

const (
	blacklistPrefix     = "token:blacklist:"
	attemptsPrefix      = "auth:attempts:"
	lockoutPrefix       = "auth:lockout:"
	refreshPrefix       = "auth:refresh:"
	familyRevokedPrefix = "auth:family:revoked:"
	sessionsPrefix      = "auth:sessions:"
)

var _ port.CacheService = (*CacheAdapter)(nil)

// CacheAdapter implements auth token blacklist, lockout, refresh rotation, and sessions in Redis.
type CacheAdapter struct {
	client *redis.Client
	logger *slog.Logger
}

// NewCacheAdapter constructs a Redis-backed auth CacheAdapter.
func NewCacheAdapter(client *redis.Client, logger *slog.Logger) *CacheAdapter {
	if logger == nil {
		logger = slog.Default()
	}
	return &CacheAdapter{client: client, logger: logger}
}

func (c *CacheAdapter) AddToBlacklist(ctx context.Context, token string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	return c.client.Set(ctx, blacklistPrefix+token, "revoked", ttl).Err()
}

func (c *CacheAdapter) IsBlacklisted(ctx context.Context, token string) (bool, error) {
	n, err := c.client.Exists(ctx, blacklistPrefix+token).Result()
	if err != nil {
		c.logger.WarnContext(ctx, "redis IsBlacklisted fallback", "error", err)
		return false, nil
	}
	return n == 1, nil
}

func (c *CacheAdapter) IncrementLoginAttempts(ctx context.Context, email string, window time.Duration) (int64, error) {
	key := attemptsPrefix + email
	count, err := c.client.Incr(ctx, key).Result()
	if err != nil {
		c.logger.WarnContext(ctx, "redis IncrementLoginAttempts fallback", "error", err)
		return 0, nil
	}
	if count == 1 && window > 0 {
		_ = c.client.Expire(ctx, key, window).Err()
	}
	return count, nil
}

func (c *CacheAdapter) ResetLoginAttempts(ctx context.Context, email string) error {
	if err := c.client.Del(ctx, attemptsPrefix+email).Err(); err != nil {
		c.logger.WarnContext(ctx, "redis ResetLoginAttempts fallback", "error", err)
	}
	return nil
}

func (c *CacheAdapter) LockAccount(ctx context.Context, email string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	if err := c.client.Set(ctx, lockoutPrefix+email, "locked", ttl).Err(); err != nil {
		c.logger.WarnContext(ctx, "redis LockAccount fallback", "error", err)
	}
	return nil
}

func (c *CacheAdapter) GetAccountLockTTL(ctx context.Context, email string) (time.Duration, error) {
	ttl, err := c.client.TTL(ctx, lockoutPrefix+email).Result()
	if err != nil {
		c.logger.WarnContext(ctx, "redis GetAccountLockTTL fallback", "error", err)
		return 0, nil
	}
	if ttl < 0 {
		return 0, nil
	}
	return ttl, nil
}

func (c *CacheAdapter) StoreRefreshToken(ctx context.Context, jti string, record domain.RefreshTokenRecord, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := c.client.Set(ctx, refreshPrefix+jti, raw, ttl).Err(); err != nil {
		c.logger.WarnContext(ctx, "redis StoreRefreshToken fallback", "error", err)
	}
	return nil
}

func (c *CacheAdapter) GetRefreshToken(ctx context.Context, jti string) (*domain.RefreshTokenRecord, error) {
	raw, err := c.client.Get(ctx, refreshPrefix+jti).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.logger.WarnContext(ctx, "redis GetRefreshToken fallback", "error", err)
		}
		return nil, nil
	}
	var rec domain.RefreshTokenRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return nil, nil
	}
	return &rec, nil
}

func (c *CacheAdapter) MarkRefreshTokenUsed(ctx context.Context, jti string, ttl time.Duration) error {
	existing, err := c.GetRefreshToken(ctx, jti)
	if err != nil || existing == nil {
		return nil
	}
	existing.Used = true
	return c.StoreRefreshToken(ctx, jti, *existing, ttl)
}

func (c *CacheAdapter) RevokeRefreshFamily(ctx context.Context, familyID string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	if err := c.client.Set(ctx, familyRevokedPrefix+familyID, "revoked", ttl).Err(); err != nil {
		c.logger.WarnContext(ctx, "redis RevokeRefreshFamily fallback", "error", err)
	}
	return nil
}

func (c *CacheAdapter) IsRefreshFamilyRevoked(ctx context.Context, familyID string) (bool, error) {
	n, err := c.client.Exists(ctx, familyRevokedPrefix+familyID).Result()
	if err != nil {
		c.logger.WarnContext(ctx, "redis IsRefreshFamilyRevoked fallback", "error", err)
		return false, nil
	}
	return n == 1, nil
}

func (c *CacheAdapter) SaveSession(ctx context.Context, userID string, session domain.ActiveSessionRecord, ttl time.Duration) error {
	raw, err := json.Marshal(session)
	if err != nil {
		return err
	}
	key := sessionsPrefix + userID
	if err := c.client.HSet(ctx, key, session.SessionID, raw).Err(); err != nil {
		c.logger.WarnContext(ctx, "redis SaveSession fallback", "error", err)
		return nil
	}
	if ttl > 0 {
		_ = c.client.Expire(ctx, key, ttl).Err()
	}
	return nil
}

func (c *CacheAdapter) GetUserSessions(ctx context.Context, userID string) ([]domain.ActiveSessionRecord, error) {
	rawMap, err := c.client.HGetAll(ctx, sessionsPrefix+userID).Result()
	if err != nil {
		c.logger.WarnContext(ctx, "redis GetUserSessions fallback", "error", err)
		return make([]domain.ActiveSessionRecord, 0), nil
	}
	sessions := make([]domain.ActiveSessionRecord, 0, len(rawMap))
	for _, raw := range rawMap {
		var rec domain.ActiveSessionRecord
		if err := json.Unmarshal([]byte(raw), &rec); err == nil {
			sessions = append(sessions, rec)
		}
	}
	return sessions, nil
}

func (c *CacheAdapter) RevokeSession(ctx context.Context, userID, sessionID string) (string, error) {
	key := sessionsPrefix + userID
	raw, err := c.client.HGet(ctx, key, sessionID).Result()
	_ = c.client.HDel(ctx, key, sessionID).Err()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.logger.WarnContext(ctx, "redis RevokeSession fallback", "error", err)
		}
		return "", nil
	}
	var rec domain.ActiveSessionRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return "", nil
	}
	return rec.FamilyID, nil
}
