package port

import (
	"context"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/shopspring/decimal"
)

// WorkerRepository defines persistence operations against workerdb.
type WorkerRepository interface {
	CreateJob(ctx context.Context, userID int64) (domain.StatementJob, error)
	FindJobByID(ctx context.Context, jobID int64) (domain.StatementJob, error)
	FindJobsByUserID(ctx context.Context, userID int64) ([]domain.StatementJob, error)
	UpdateJobStatus(ctx context.Context, jobID int64, status string, pdfPath *string, errorMessage *string) (domain.StatementJob, error)
	CreateAuditLog(ctx context.Context, entry domain.AuditLog) (domain.AuditLog, error)
	FindAuditLogsByUserID(ctx context.Context, userID int64) ([]domain.AuditLog, error)
}

// PDFGenerator renders bank statement files and transaction receipt PDF buffers.
type PDFGenerator interface {
	GenerateStatementPDF(ctx context.Context, jobID, userID int64) (string, error)
	GenerateTransactionReceiptPDF(ctx context.Context, data domain.TransactionReceiptData) ([]byte, error)
	StatementsDir() string
}

// TransactionFetcher fetches transaction details from transaction-service.
type TransactionFetcher interface {
	GetTransactionByID(ctx context.Context, transactionID int64) (*domain.RemoteTransaction, error)
}

// WorkerService defines the application use-cases for worker-service.
type WorkerService interface {
	RequestStatement(ctx context.Context, userID int64) (domain.StatementJob, error)
	GetJob(ctx context.Context, jobID int64) (domain.StatementJob, error)
	GetJobsByUser(ctx context.Context, userID int64) ([]domain.StatementJob, error)
	ResolveStatementPDFPath(ctx context.Context, jobID int64) (string, error)
	GetAuditLogsForUser(ctx context.Context, userID int64) ([]domain.AuditLog, error)
	RecordTransactionAudit(ctx context.Context, fromUserID, toUserID *int64, amount decimal.Decimal, eventType, details string) (domain.AuditLog, error)
	GenerateTransactionReceipt(ctx context.Context, transactionID int64, hints domain.TransactionReceiptHints) ([]byte, error)
	Wait(ctx context.Context) error
}
