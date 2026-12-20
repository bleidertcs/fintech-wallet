package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type relayRepoStub struct {
	events    []domain.OutboxEvent
	published []string
	failed    []string
}

func (r *relayRepoStub) CommitTransfer(context.Context, domain.Transaction, domain.OutboxEvent, *domain.IdempotencyRecord) (domain.Transaction, error) {
	return domain.Transaction{}, nil
}
func (r *relayRepoStub) FindTransactionByID(context.Context, int64) (domain.Transaction, error) {
	return domain.Transaction{}, nil
}
func (r *relayRepoStub) FindTransactionsByUser(context.Context, int64) ([]domain.Transaction, error) {
	return nil, nil
}
func (r *relayRepoStub) FindAllTransactions(context.Context) ([]domain.Transaction, error) {
	return nil, nil
}
func (r *relayRepoStub) IdempotencyExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (r *relayRepoStub) CreateMoneyRequest(context.Context, domain.MoneyRequest) (domain.MoneyRequest, error) {
	return domain.MoneyRequest{}, nil
}
func (r *relayRepoStub) FindMoneyRequestByID(context.Context, int64) (domain.MoneyRequest, error) {
	return domain.MoneyRequest{}, nil
}
func (r *relayRepoStub) FindMoneyRequestsByUser(context.Context, int64) ([]domain.MoneyRequest, error) {
	return nil, nil
}
func (r *relayRepoStub) UpdateMoneyRequestStatus(context.Context, int64, string, string) (domain.MoneyRequest, error) {
	return domain.MoneyRequest{}, nil
}
func (r *relayRepoStub) ClaimPendingOutboxEvents(_ context.Context, _ int) ([]domain.OutboxEvent, error) {
	return r.events, nil
}
func (r *relayRepoStub) MarkOutboxPublished(_ context.Context, id string) error {
	r.published = append(r.published, id)
	return nil
}
func (r *relayRepoStub) MarkOutboxFailed(_ context.Context, id string) error {
	r.failed = append(r.failed, id)
	return nil
}

type relayPubStub struct {
	err     error
	lastKey string
}

func (p *relayPubStub) Publish(_ context.Context, _, key string, _ []byte) error {
	p.lastKey = key
	return p.err
}

func TestOutboxRelay_FlushOnce(t *testing.T) {
	payload, err := json.Marshal(domain.DualTransferEvent{
		FromUser:      7,
		ToUser:        8,
		Amount:        12.5,
		TransactionID: "10",
		Data:          domain.TransferEventData{FromUser: 7, ToUser: 8, Amount: 12.5, TransactionID: "10"},
	})
	require.NoError(t, err)
	_ = decimal.Zero

	t.Run("marks published and keys by fromUser", func(t *testing.T) {
		repo := &relayRepoStub{events: []domain.OutboxEvent{{ID: "ev-1", AggregateID: "10", Payload: payload}}}
		pub := &relayPubStub{}
		relay := NewOutboxRelay(repo, pub, "transfer_completed", nil)

		relay.FlushOnce(context.Background())
		assert.Equal(t, "7", pub.lastKey)
		assert.Equal(t, []string{"ev-1"}, repo.published)
		assert.Empty(t, repo.failed)
	})

	t.Run("marks failed when publisher errors", func(t *testing.T) {
		repo := &relayRepoStub{events: []domain.OutboxEvent{{ID: "ev-2", AggregateID: "10", Payload: payload}}}
		pub := &relayPubStub{err: errors.New("kafka down")}
		relay := NewOutboxRelay(repo, pub, "transfer_completed", nil)

		relay.FlushOnce(context.Background())
		assert.Empty(t, repo.published)
		assert.Equal(t, []string{"ev-2"}, repo.failed)
	})
}
