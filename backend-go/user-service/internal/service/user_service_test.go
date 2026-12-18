package service

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/port"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memoryUserRepo struct {
	mu     sync.Mutex
	nextID int64
	byID   map[int64]*domain.UserProfile
}

func newMemoryUserRepo() *memoryUserRepo {
	return &memoryUserRepo{
		nextID: 1,
		byID:   make(map[int64]*domain.UserProfile),
	}
}

func (m *memoryUserRepo) FindByID(_ context.Context, id int64) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byID[id]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	clone := *p
	return &clone, nil
}

func (m *memoryUserRepo) FindByEmail(_ context.Context, email string) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email))
	for _, p := range m.byID {
		if strings.ToLower(p.Email) == key {
			clone := *p
			return &clone, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (m *memoryUserRepo) FindAll(_ context.Context) ([]*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*domain.UserProfile, 0, len(m.byID))
	for _, p := range m.byID {
		clone := *p
		out = append(out, &clone)
	}
	return out, nil
}

func (m *memoryUserRepo) Save(_ context.Context, profile *domain.UserProfile) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clone := *profile
	if clone.ID == 0 {
		clone.ID = m.nextID
		m.nextID++
	}
	m.byID[clone.ID] = &clone
	res := clone
	return &res, nil
}

func (m *memoryUserRepo) UpdateBalance(_ context.Context, id int64, delta decimal.Decimal) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byID[id]
	if !ok {
		return false, nil
	}
	next := p.Balance.Add(delta).Round(2)
	if next.IsNegative() {
		return false, nil
	}
	p.Balance = next
	return true, nil
}

func (m *memoryUserRepo) UpdateSettings(_ context.Context, id int64, dailyLimit *decimal.Decimal, currency *string) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byID[id]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	if dailyLimit != nil {
		p.DailyLimit = dailyLimit.Round(2)
	}
	if currency != nil {
		p.Currency = *currency
	}
	clone := *p
	return &clone, nil
}

func TestUserService_CreateAndIdempotency(t *testing.T) {
	repo := newMemoryUserRepo()
	svc := NewUserService(repo)
	ctx := context.Background()

	created, err := svc.CreateProfile(ctx, port.CreateProfileInput{
		Name:           "",
		Email:          "Alice@Fintech.com",
		InitialBalance: decimal.RequireFromString("10000.00"),
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), created.ID)
	assert.Equal(t, "alice", created.Name)
	assert.Equal(t, "alice@fintech.com", created.Email)
	assert.True(t, created.Balance.Equal(decimal.RequireFromString("10000.00")))
	assert.True(t, created.DailyLimit.Equal(decimal.RequireFromString("50000.00")))
	assert.Equal(t, "VES", created.Currency)

	// Second creation with same email returns existing profile idempotently
	again, err := svc.CreateProfile(ctx, port.CreateProfileInput{
		Name:           "Different Name",
		Email:          "alice@fintech.com",
		InitialBalance: decimal.RequireFromString("0.00"),
	})
	require.NoError(t, err)
	assert.Equal(t, created.ID, again.ID)
	assert.True(t, again.Balance.Equal(decimal.RequireFromString("10000.00")))
}

func TestUserService_UpdateBalanceAndSettings(t *testing.T) {
	repo := newMemoryUserRepo()
	svc := NewUserService(repo)
	ctx := context.Background()

	user, err := svc.CreateProfile(ctx, port.CreateProfileInput{
		Name:           "Bob",
		Email:          "bob@fintech.com",
		InitialBalance: decimal.RequireFromString("500.50"),
	})
	require.NoError(t, err)

	// Debit within balance succeeds
	res, err := svc.UpdateBalance(ctx, user.ID, decimal.RequireFromString("-100.25"))
	require.NoError(t, err)
	assert.True(t, res.Success)
	assert.True(t, res.Profile.Balance.Equal(decimal.RequireFromString("400.25")))

	// Debit exceeding balance fails with ErrInsufficientBalance
	resFail, err := svc.UpdateBalance(ctx, user.ID, decimal.RequireFromString("-500.00"))
	require.ErrorIs(t, err, domain.ErrInsufficientBalance)
	assert.False(t, resFail.Success)
	assert.Equal(t, "Saldo insuficiente", resFail.Message)

	// Update settings
	newLimit := decimal.RequireFromString("75000.00")
	newCur := "usd"
	updated, err := svc.UpdateSettings(ctx, user.ID, port.UpdateSettingsInput{
		DailyLimit: &newLimit,
		Currency:   &newCur,
	})
	require.NoError(t, err)
	assert.True(t, updated.DailyLimit.Equal(newLimit))
	assert.Equal(t, "USD", updated.Currency)
}
