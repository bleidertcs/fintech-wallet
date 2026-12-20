package redis

import (
	"context"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQRIntentStore_MemoryFallback(t *testing.T) {
	store := NewQRIntentStore(nil)
	amt := decimal.RequireFromString("125.50")
	now := time.Now().UTC()

	intent := domain.QRIntent{
		IntentID:    "qr-1",
		RecipientID: 2,
		Amount:      &amt,
		Currency:    "VES",
		SingleUse:   true,
		CreatedAt:   now,
		ExpiresAt:   now.Add(5 * time.Minute),
	}

	require.NoError(t, store.Save(context.Background(), intent, 5*time.Minute))

	got, err := store.Get(context.Background(), "qr-1")
	require.NoError(t, err)
	assert.Equal(t, int64(2), got.RecipientID)
	require.NotNil(t, got.Amount)
	assert.True(t, got.Amount.Equal(amt))

	consumed, err := store.Consume(context.Background(), "qr-1")
	require.NoError(t, err)
	assert.Equal(t, "qr-1", consumed.IntentID)

	_, err = store.Get(context.Background(), "qr-1")
	assert.ErrorIs(t, err, domain.ErrQRIntentNotFound)

	// Expired intent is rejected and pruned.
	expired := intent
	expired.IntentID = "qr-expired"
	expired.ExpiresAt = now.Add(-time.Second)
	require.NoError(t, store.Save(context.Background(), expired, time.Second))
	_, err = store.Get(context.Background(), "qr-expired")
	assert.ErrorIs(t, err, domain.ErrQRIntentNotFound)
}

func TestIdempotencyStore_NilClient(t *testing.T) {
	store := NewIdempotencyStore(nil)
	acquired, err := store.Acquire(context.Background(), "k1", time.Minute)
	assert.False(t, acquired)
	assert.Error(t, err)
	assert.NoError(t, store.MarkProcessed(context.Background(), "k1", time.Minute))
	assert.NoError(t, store.Release(context.Background(), "k1"))
}
