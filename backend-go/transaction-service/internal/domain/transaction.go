package domain

import (
	"errors"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// Domain status constants matching transactiondb schemas.
const (
	TxStatusSuccess      = "SUCCESS"
	RequestStatusPending = "PENDING"
	RequestStatusAccept  = "ACCEPTED"
	RequestStatusReject  = "REJECTED"
	OutboxStatusPending    = "PENDING"
	OutboxStatusProcessing = "PROCESSING"
	OutboxStatusFailed     = "FAILED"
	OutboxStatusPub        = "PUBLISHED"
	IdemStatusCompleted  = "COMPLETED"
	EventTypeTransfer    = "TRANSFER_COMPLETED"
	AggregateTransaction = "Transaction"
)

// AppError carries an HTTP status code and exact Spanish/English parity message (SDD INV-03).
type AppError struct {
	StatusCode int
	Message    string
}

func (e *AppError) Error() string {
	return e.Message
}

// NewAppError constructs a typed domain/HTTP error.
func NewAppError(statusCode int, message string) *AppError {
	return &AppError{StatusCode: statusCode, Message: message}
}

// Sentinel errors for repository lookup and state checks.
var (
	ErrUserNotFound       = errors.New("user not found")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrTxNotFound         = errors.New("transaction not found")
	ErrRequestNotFound    = errors.New("money request not found")
	ErrQRIntentNotFound   = errors.New("qr intent not found")
	ErrDuplicateIdem      = errors.New("duplicate idempotency key")
	ErrInvalidRequestBody = errors.New("invalid request body")
)

// UserProfile is the normalized user representation retrieved via gRPC user-service.
type UserProfile struct {
	ID         int64
	Name       string
	Email      string
	Balance    decimal.Decimal
	DailyLimit decimal.Decimal
	Currency   string
}

// Transaction is the domain entity for transactiondb.transactions.
type Transaction struct {
	ID         int64
	FromUserID int64
	ToUserID   int64
	Amount     decimal.Decimal
	Status     string
	CreatedAt  time.Time
}

// TransferResponseDTO matches the exact JSON contract in SDD Section 3.2 (INV-01).
type TransferResponseDTO struct {
	ID         int64     `json:"id"`
	FromUserID int64     `json:"fromUserId"`
	ToUserID   int64     `json:"toUserId"`
	Amount     float64   `json:"amount"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}

// ToDTO converts a Transaction into its external JSON representation.
func (t Transaction) ToDTO() TransferResponseDTO {
	amt, _ := t.Amount.Float64()
	return TransferResponseDTO{
		ID:         t.ID,
		FromUserID: t.FromUserID,
		ToUserID:   t.ToUserID,
		Amount:     amt,
		Status:     t.Status,
		CreatedAt:  t.CreatedAt.UTC(),
	}
}

// MoneyRequest is the domain entity for transactiondb.money_requests.
type MoneyRequest struct {
	ID          int64
	RequesterID int64
	TargetID    int64
	Amount      decimal.Decimal
	Message     *string
	Status      string
	CreatedAt   time.Time
}

// MoneyRequestDTO matches the exact JSON contract in SDD Section 3.4 (INV-01, INV-05).
type MoneyRequestDTO struct {
	ID          int64     `json:"id"`
	RequesterID int64     `json:"requesterId"`
	TargetID    int64     `json:"targetId"`
	Amount      float64   `json:"amount"`
	Message     *string   `json:"message,omitempty"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ToDTO converts a MoneyRequest into its external JSON representation.
func (m MoneyRequest) ToDTO() MoneyRequestDTO {
	amt, _ := m.Amount.Float64()
	return MoneyRequestDTO{
		ID:          m.ID,
		RequesterID: m.RequesterID,
		TargetID:    m.TargetID,
		Amount:      amt,
		Message:     m.Message,
		Status:      m.Status,
		CreatedAt:   m.CreatedAt.UTC(),
	}
}

// OutboxEvent represents a durable event row for transactional outbox publishing.
type OutboxEvent struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       []byte
	Status        string
	CreatedAt     time.Time
	ProcessedAt   *time.Time
}

// IdempotencyRecord represents a durable idempotency record in PostgreSQL.
type IdempotencyRecord struct {
	ID          string
	UserID      int64
	Key         string
	RequestHash string
	Response    []byte
	Status      string
	CreatedAt   time.Time
}

// TransferCommand is the unified CQRS command used by POST /transactions/transfer and PUT /transactions/requests/:id/accept.
type TransferCommand struct {
	FromUserID     int64
	ToUserID       int64
	Amount         decimal.Decimal
	Description    string
	IdempotencyKey string
	QRIntentID     string
	CorrelationID  string
}

// CreateMoneyRequestCommand defines input for POST /transactions/request.
type CreateMoneyRequestCommand struct {
	RequesterID int64
	TargetID    int64
	Amount      decimal.Decimal
	Message     *string
}

// CreateQRIntentCommand defines input for POST /transactions/qr-intent.
type CreateQRIntentCommand struct {
	RecipientID int64
	Amount      *decimal.Decimal
	Currency    string
	Description *string
	TTLSeconds  int
}

// QRIntent represents a single-use dynamic QR payment intent (SDD Section 3.3 / PR #10).
type QRIntent struct {
	IntentID    string           `json:"intentId"`
	RecipientID int64            `json:"recipientId"`
	Amount      *decimal.Decimal `json:"-"`
	Currency    string           `json:"currency"`
	Description *string          `json:"description,omitempty"`
	SingleUse   bool             `json:"singleUse"`
	CreatedAt   time.Time        `json:"createdAt"`
	ExpiresAt   time.Time        `json:"expiresAt"`
}

// QRIntentDTO serializes Amount as a JSON number when set (INV-01).
type QRIntentDTO struct {
	IntentID    string    `json:"intentId"`
	RecipientID int64     `json:"recipientId"`
	Amount      *float64  `json:"amount,omitempty"`
	Currency    string    `json:"currency"`
	Description *string   `json:"description,omitempty"`
	SingleUse   bool      `json:"singleUse"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// ToDTO converts a QRIntent into its external JSON representation.
func (q QRIntent) ToDTO() QRIntentDTO {
	var amt *float64
	if q.Amount != nil {
		f, _ := q.Amount.Float64()
		amt = &f
	}
	return QRIntentDTO{
		IntentID:    q.IntentID,
		RecipientID: q.RecipientID,
		Amount:      amt,
		Currency:    q.Currency,
		Description: q.Description,
		SingleUse:   q.SingleUse,
		CreatedAt:   q.CreatedAt.UTC(),
		ExpiresAt:   q.ExpiresAt.UTC(),
	}
}

// DualTransferEvent is the SDD Section 4.2 dual Kafka envelope for transfer_completed.
// Mirrors transactionId, fromUser, toUser, amount, currency at both root and nested data.
type DualTransferEvent struct {
	EventID       string            `json:"eventId"`
	EventType     string            `json:"eventType"`
	Version       int               `json:"version"`
	OccurredAt    string            `json:"occurredAt"`
	Producer      string            `json:"producer"`
	CorrelationID string            `json:"correlationId"`
	TransactionID string            `json:"transactionId"`
	FromUser      int64             `json:"fromUser"`
	ToUser        int64             `json:"toUser"`
	Amount        float64           `json:"amount"`
	Currency      string            `json:"currency"`
	Data          TransferEventData `json:"data"`
}

// TransferEventData is the nested payload inside DualTransferEvent.
type TransferEventData struct {
	TransactionID string  `json:"transactionId"`
	FromUser      int64   `json:"fromUser"`
	ToUser        int64   `json:"toUser"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
}

// ErrorText returns the HTTP status phrase matching NestJS error payloads.
func ErrorText(status int) string {
	if text := http.StatusText(status); text != "" {
		return text
	}
	return "Error"
}
