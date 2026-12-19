package port

import (
	"context"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/shopspring/decimal"
)

// TransactionRepository defines persistence operations on transactiondb.
type TransactionRepository interface {
	CommitTransfer(
		ctx context.Context,
		tx domain.Transaction,
		outbox domain.OutboxEvent,
		idem *domain.IdempotencyRecord,
	) (domain.Transaction, error)
	FindTransactionByID(ctx context.Context, id int64) (domain.Transaction, error)
	FindTransactionsByUser(ctx context.Context, userID int64) ([]domain.Transaction, error)
	FindAllTransactions(ctx context.Context) ([]domain.Transaction, error)
	IdempotencyExists(ctx context.Context, userID int64, key string) (bool, error)

	CreateMoneyRequest(ctx context.Context, req domain.MoneyRequest) (domain.MoneyRequest, error)
	FindMoneyRequestByID(ctx context.Context, id int64) (domain.MoneyRequest, error)
	FindMoneyRequestsByUser(ctx context.Context, userID int64) ([]domain.MoneyRequest, error)
	UpdateMoneyRequestStatus(ctx context.Context, id int64, expectedStatus, newStatus string) (domain.MoneyRequest, error)

	ClaimPendingOutboxEvents(ctx context.Context, limit int) ([]domain.OutboxEvent, error)
	MarkOutboxPublished(ctx context.Context, id string) error
	MarkOutboxFailed(ctx context.Context, id string) error
}

// UserServiceClient abstracts S2S gRPC calls to user-service.
type UserServiceClient interface {
	GetUserByID(ctx context.Context, userID int64) (domain.UserProfile, error)
	UpdateBalance(ctx context.Context, userID int64, delta decimal.Decimal) (bool, domain.UserProfile, error)
}

// IdempotencyStore manages distributed Redis locks for transfer idempotency.
type IdempotencyStore interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (acquired bool, err error)
	MarkProcessed(ctx context.Context, key string, ttl time.Duration) error
	Release(ctx context.Context, key string) error
}

// QRIntentStore manages single-use dynamic QR payment intents (Redis + fallback).
type QRIntentStore interface {
	Save(ctx context.Context, intent domain.QRIntent, ttl time.Duration) error
	Get(ctx context.Context, intentID string) (domain.QRIntent, error)
	Consume(ctx context.Context, intentID string) (domain.QRIntent, error)
}

// EventPublisher publishes transfer_completed events to Kafka.
type EventPublisher interface {
	Publish(ctx context.Context, topic, key string, payload []byte) error
}

// OutboxNotifier wakes up the outbox relay immediately after commit.
type OutboxNotifier interface {
	Notify()
}

// TransactionService defines all application use-cases for transaction-service.
type TransactionService interface {
	TransferMoney(ctx context.Context, cmd domain.TransferCommand) (domain.Transaction, error)
	GetTransactionByID(ctx context.Context, id int64) (domain.Transaction, error)
	GetTransactionsByUser(ctx context.Context, userID int64) ([]domain.Transaction, error)
	GetAllTransactions(ctx context.Context) ([]domain.Transaction, error)

	CreateMoneyRequest(ctx context.Context, cmd domain.CreateMoneyRequestCommand) (domain.MoneyRequest, error)
	GetMoneyRequestsByUser(ctx context.Context, userID int64) ([]domain.MoneyRequest, error)
	AcceptMoneyRequest(ctx context.Context, requestID int64, correlationID string) (domain.Transaction, error)
	RejectMoneyRequest(ctx context.Context, requestID int64) (domain.MoneyRequest, error)

	CreateQRIntent(ctx context.Context, cmd domain.CreateQRIntentCommand) (domain.QRIntent, error)
	GetQRIntent(ctx context.Context, intentID string) (domain.QRIntent, error)
}
