package domain

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// Job status constants matching workerdb.statement_jobs.
const (
	JobStatusPending    = "PENDING"
	JobStatusInProgress = "IN_PROGRESS"
	JobStatusCompleted  = "COMPLETED"
	JobStatusFailed     = "FAILED"
)

// Audit event type constants matching workerdb.audit_logs.
const (
	EventTransferCompleted = "TRANSFER_COMPLETED"
	EventDLQTransferFailed = "DLQ_TRANSFER_FAILED"
)

// Domain sentinel errors.
var (
	ErrJobNotFound      = errors.New("statement job not found")
	ErrJobNotReady      = errors.New("statement job is not completed")
	ErrStatementMissing = errors.New("statement pdf file not found")
	ErrReceiptNotFound  = errors.New("transaction not found for receipt generation")
)

// StatementJob represents an asynchronous PDF bank statement job.
type StatementJob struct {
	ID           int64      `json:"id"`
	UserID       int64      `json:"userId"`
	Status       string     `json:"status"`
	PDFPath      *string    `json:"pdfPath,omitempty"`
	ErrorMessage *string    `json:"errorMessage,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	CompletedAt  *time.Time `json:"completedAt,omitempty"`
}

// AuditLog represents an audit record stored in workerdb.audit_logs.
type AuditLog struct {
	ID         int64           `json:"id"`
	FromUserID *int64          `json:"fromUserId,omitempty"`
	ToUserID   *int64          `json:"toUserId,omitempty"`
	Amount     decimal.Decimal `json:"-"`
	EventType  string          `json:"eventType"`
	Details    *string         `json:"details,omitempty"`
	Timestamp  time.Time       `json:"timestamp"`
}

// AuditLogDTO serializes Amount as a JSON number for frontend/NestJS parity.
type AuditLogDTO struct {
	ID         int64     `json:"id"`
	FromUserID *int64    `json:"fromUserId,omitempty"`
	ToUserID   *int64    `json:"toUserId,omitempty"`
	Amount     float64   `json:"amount"`
	EventType  string    `json:"eventType"`
	Details    *string   `json:"details,omitempty"`
	Timestamp  time.Time `json:"timestamp"`
}

// ToDTO converts an AuditLog entity into its external JSON representation.
func (a AuditLog) ToDTO() AuditLogDTO {
	amt, _ := a.Amount.Float64()
	return AuditLogDTO{
		ID:         a.ID,
		FromUserID: a.FromUserID,
		ToUserID:   a.ToUserID,
		Amount:     amt,
		EventType:  a.EventType,
		Details:    a.Details,
		Timestamp:  a.Timestamp,
	}
}

// TransactionReceiptData holds data used to render an individual transaction PDF receipt.
type TransactionReceiptData struct {
	TransactionID int64
	FromUserID    *int64
	ToUserID      *int64
	FromName      string
	ToName        string
	Amount        decimal.Decimal
	Currency      string
	Status        string
	CreatedAt     time.Time
}

// TransactionReceiptHints provides optional fallback fields when transaction-service is unreachable.
type TransactionReceiptHints struct {
	FromUserID *int64
	ToUserID   *int64
	FromName   string
	ToName     string
	Amount     *decimal.Decimal
	Currency   string
	Status     string
	CreatedAt  *time.Time
}

// RemoteTransaction represents the JSON payload returned by GET /transactions/:id.
type RemoteTransaction struct {
	ID         int64           `json:"id"`
	FromUserID *int64          `json:"fromUserId"`
	ToUserID   *int64          `json:"toUserId"`
	Amount     decimal.Decimal `json:"amount"`
	Status     string          `json:"status"`
	CreatedAt  *time.Time      `json:"createdAt"`
}
