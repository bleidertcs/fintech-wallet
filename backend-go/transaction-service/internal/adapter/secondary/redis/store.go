package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

const (
	idemPrefix     = "transaction:idempotency:"
	qrIntentPrefix = "transaction:qr-intent:"
)

// IdempotencyStore implements port.IdempotencyStore on Redis.
type IdempotencyStore struct {
	client *redis.Client
}

// NewIdempotencyStore creates a Redis-backed IdempotencyStore.
func NewIdempotencyStore(client *redis.Client) *IdempotencyStore {
	return &IdempotencyStore{client: client}
}

// Acquire executes SET transaction:idempotency:<key> "PROCESSING" EX <ttl> NX.
func (s *IdempotencyStore) Acquire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if s.client == nil {
		return false, errors.New("redis client is nil")
	}
	return s.client.SetNX(ctx, idemPrefix+key, "PROCESSING", ttl).Result()
}

// MarkProcessed executes SET transaction:idempotency:<key> "PROCESSED" EX <ttl>.
func (s *IdempotencyStore) MarkProcessed(ctx context.Context, key string, ttl time.Duration) error {
	if s.client == nil {
		return nil
	}
	return s.client.Set(ctx, idemPrefix+key, "PROCESSED", ttl).Err()
}

// Release deletes the Redis idempotency lock key.
func (s *IdempotencyStore) Release(ctx context.Context, key string) error {
	if s.client == nil {
		return nil
	}
	return s.client.Del(ctx, idemPrefix+key).Err()
}

type storedQRIntent struct {
	IntentID    string    `json:"intentId"`
	RecipientID int64     `json:"recipientId"`
	Amount      *string   `json:"amount,omitempty"`
	Currency    string    `json:"currency"`
	Description *string   `json:"description,omitempty"`
	SingleUse   bool      `json:"singleUse"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

func marshalQRIntent(q domain.QRIntent) ([]byte, error) {
	var amt *string
	if q.Amount != nil {
		s := q.Amount.StringFixed(2)
		amt = &s
	}
	return json.Marshal(storedQRIntent{
		IntentID:    q.IntentID,
		RecipientID: q.RecipientID,
		Amount:      amt,
		Currency:    q.Currency,
		Description: q.Description,
		SingleUse:   q.SingleUse,
		CreatedAt:   q.CreatedAt,
		ExpiresAt:   q.ExpiresAt,
	})
}

func unmarshalQRIntent(raw []byte) (domain.QRIntent, error) {
	var s storedQRIntent
	if err := json.Unmarshal(raw, &s); err != nil {
		return domain.QRIntent{}, err
	}
	var amt *decimal.Decimal
	if s.Amount != nil && *s.Amount != "" {
		d, err := decimal.NewFromString(*s.Amount)
		if err != nil {
			return domain.QRIntent{}, err
		}
		amt = &d
	}
	return domain.QRIntent{
		IntentID:    s.IntentID,
		RecipientID: s.RecipientID,
		Amount:      amt,
		Currency:    s.Currency,
		Description: s.Description,
		SingleUse:   s.SingleUse,
		CreatedAt:   s.CreatedAt,
		ExpiresAt:   s.ExpiresAt,
	}, nil
}

// QRIntentStore implements port.QRIntentStore on Redis using atomic GETDEL,
// with an in-memory fallback when Redis is unavailable.
type QRIntentStore struct {
	client *redis.Client
	mu     sync.Mutex
	mem    map[string]domain.QRIntent
}

// NewQRIntentStore creates a Redis-backed QRIntentStore with memory fallback.
func NewQRIntentStore(client *redis.Client) *QRIntentStore {
	return &QRIntentStore{
		client: client,
		mem:    make(map[string]domain.QRIntent),
	}
}

// Save persists a dynamic QR intent with TTL.
func (s *QRIntentStore) Save(ctx context.Context, intent domain.QRIntent, ttl time.Duration) error {
	if s.client != nil {
		raw, err := marshalQRIntent(intent)
		if err != nil {
			return fmt.Errorf("marshal qr intent: %w", err)
		}
		if err := s.client.Set(ctx, qrIntentPrefix+intent.IntentID, raw, ttl).Err(); err == nil {
			return nil
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mem[intent.IntentID] = intent
	return nil
}

// Get retrieves an active QR intent without consuming it.
func (s *QRIntentStore) Get(ctx context.Context, intentID string) (domain.QRIntent, error) {
	if s.client != nil {
		raw, err := s.client.Get(ctx, qrIntentPrefix+intentID).Bytes()
		if err == nil {
			return unmarshalQRIntent(raw)
		}
		if errors.Is(err, redis.Nil) {
			return domain.QRIntent{}, domain.ErrQRIntentNotFound
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	intent, ok := s.mem[intentID]
	if !ok || time.Now().UTC().After(intent.ExpiresAt) {
		delete(s.mem, intentID)
		return domain.QRIntent{}, domain.ErrQRIntentNotFound
	}
	return intent, nil
}

// Consume atomically reads and deletes a QR intent using Redis GETDEL.
func (s *QRIntentStore) Consume(ctx context.Context, intentID string) (domain.QRIntent, error) {
	if s.client != nil {
		raw, err := s.client.GetDel(ctx, qrIntentPrefix+intentID).Bytes()
		if err == nil {
			return unmarshalQRIntent(raw)
		}
		if errors.Is(err, redis.Nil) {
			return domain.QRIntent{}, domain.ErrQRIntentNotFound
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	intent, ok := s.mem[intentID]
	delete(s.mem, intentID)
	if !ok || time.Now().UTC().After(intent.ExpiresAt) {
		return domain.QRIntent{}, domain.ErrQRIntentNotFound
	}
	return intent, nil
}
