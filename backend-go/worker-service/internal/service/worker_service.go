package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/port"
	"github.com/shopspring/decimal"
)

const defaultMaxConcurrentPDFJobs = 4

// WorkerService implements port.WorkerService.
type WorkerService struct {
	repo      port.WorkerRepository
	pdfGen    port.PDFGenerator
	txFetcher port.TransactionFetcher
	logger    *slog.Logger
	sem       chan struct{}
	wg        sync.WaitGroup
}

// NewWorkerService creates a new WorkerService instance with a bounded PDF generation pool.
func NewWorkerService(
	repo port.WorkerRepository,
	pdfGen port.PDFGenerator,
	txFetcher port.TransactionFetcher,
	logger *slog.Logger,
) *WorkerService {
	if logger == nil {
		logger = slog.Default()
	}
	return &WorkerService{
		repo:      repo,
		pdfGen:    pdfGen,
		txFetcher: txFetcher,
		logger:    logger,
		sem:       make(chan struct{}, defaultMaxConcurrentPDFJobs),
	}
}

// RequestStatement persists a PENDING job and triggers asynchronous PDF generation.
func (s *WorkerService) RequestStatement(ctx context.Context, userID int64) (domain.StatementJob, error) {
	s.logger.InfoContext(ctx, "creating bank statement job", "userId", userID)

	job, err := s.repo.CreateJob(ctx, userID)
	if err != nil {
		return domain.StatementJob{}, fmt.Errorf("create statement job: %w", err)
	}

	bgCtx := context.WithoutCancel(ctx)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				s.logger.ErrorContext(bgCtx, "recovered panic in pdf generation worker", "jobId", job.ID, "panic", r)
				errMsg := fmt.Sprintf("internal error generating pdf: %v", r)
				_, _ = s.repo.UpdateJobStatus(bgCtx, job.ID, domain.JobStatusFailed, nil, &errMsg)
			}
		}()

		s.sem <- struct{}{}
		defer func() { <-s.sem }()

		s.processPDFGeneration(bgCtx, job.ID, userID)
	}()

	return job, nil
}

func (s *WorkerService) processPDFGeneration(ctx context.Context, jobID, userID int64) {
	genCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if _, err := s.repo.UpdateJobStatus(genCtx, jobID, domain.JobStatusInProgress, nil, nil); err != nil {
		s.logger.ErrorContext(genCtx, "failed to mark statement job IN_PROGRESS", "jobId", jobID, "error", err)
		return
	}

	pdfPath, err := s.pdfGen.GenerateStatementPDF(genCtx, jobID, userID)
	if err != nil {
		telemetry.Metrics().RecordWorkerPDF(genCtx, "statement", "failed")
		errMsg := err.Error()
		s.logger.ErrorContext(genCtx, "statement pdf generation failed", "jobId", jobID, "error", err)
		if _, updateErr := s.repo.UpdateJobStatus(genCtx, jobID, domain.JobStatusFailed, nil, &errMsg); updateErr != nil {
			s.logger.ErrorContext(genCtx, "failed to mark statement job FAILED", "jobId", jobID, "error", updateErr)
		}
		return
	}
	telemetry.Metrics().RecordWorkerPDF(genCtx, "statement", "completed")

	if _, err := s.repo.UpdateJobStatus(genCtx, jobID, domain.JobStatusCompleted, &pdfPath, nil); err != nil {
		s.logger.ErrorContext(genCtx, "failed to mark statement job COMPLETED", "jobId", jobID, "error", err)
		return
	}
	s.logger.InfoContext(genCtx, "statement pdf generated successfully", "jobId", jobID, "pdfPath", pdfPath)
}

// GetJob returns a single statement job by ID.
func (s *WorkerService) GetJob(ctx context.Context, jobID int64) (domain.StatementJob, error) {
	return s.repo.FindJobByID(ctx, jobID)
}

// GetJobsByUser returns all statement jobs for a user (empty slice if none).
func (s *WorkerService) GetJobsByUser(ctx context.Context, userID int64) ([]domain.StatementJob, error) {
	jobs, err := s.repo.FindJobsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if jobs == nil {
		return []domain.StatementJob{}, nil
	}
	return jobs, nil
}

// ResolveStatementPDFPath validates readiness, confines the path to StatementsDir, and confirms existence.
func (s *WorkerService) ResolveStatementPDFPath(ctx context.Context, jobID int64) (string, error) {
	job, err := s.repo.FindJobByID(ctx, jobID)
	if err != nil {
		return "", err
	}
	if job.Status != domain.JobStatusCompleted || job.PDFPath == nil || strings.TrimSpace(*job.PDFPath) == "" {
		return "", domain.ErrJobNotReady
	}

	absFile, err := filepath.Abs(*job.PDFPath)
	if err != nil {
		return "", domain.ErrStatementMissing
	}

	baseDir := s.pdfGen.StatementsDir()
	if baseDir != "" {
		absBase, err := filepath.Abs(baseDir)
		if err != nil {
			return "", domain.ErrStatementMissing
		}
		rel, err := filepath.Rel(absBase, absFile)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return "", domain.ErrStatementMissing
		}
	}

	if _, err := os.Stat(absFile); err != nil {
		return "", domain.ErrStatementMissing
	}
	return absFile, nil
}

// GetAuditLogsForUser returns audit logs where the user is sender or recipient.
func (s *WorkerService) GetAuditLogsForUser(ctx context.Context, userID int64) ([]domain.AuditLog, error) {
	logs, err := s.repo.FindAuditLogsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if logs == nil {
		return []domain.AuditLog{}, nil
	}
	return logs, nil
}

// RecordTransactionAudit appends an audit entry to workerdb.audit_logs.
func (s *WorkerService) RecordTransactionAudit(
	ctx context.Context,
	fromUserID, toUserID *int64,
	amount decimal.Decimal,
	eventType, details string,
) (domain.AuditLog, error) {
	s.logger.InfoContext(ctx, "recording audit log", "eventType", eventType, "amount", amount.StringFixed(2))

	var detPtr *string
	if details != "" {
		detPtr = &details
	}

	return s.repo.CreateAuditLog(ctx, domain.AuditLog{
		FromUserID: fromUserID,
		ToUserID:   toUserID,
		Amount:     amount,
		EventType:  eventType,
		Details:    detPtr,
		Timestamp:  time.Now().UTC(),
	})
}

// GenerateTransactionReceipt fetches transaction data (with fallback to hints) and renders an A5 PDF receipt.
func (s *WorkerService) GenerateTransactionReceipt(
	ctx context.Context,
	transactionID int64,
	hints domain.TransactionReceiptHints,
) ([]byte, error) {
	data := domain.TransactionReceiptData{
		TransactionID: transactionID,
		FromUserID:    hints.FromUserID,
		ToUserID:      hints.ToUserID,
		FromName:      hints.FromName,
		ToName:        hints.ToName,
		Currency:      hints.Currency,
		Status:        hints.Status,
	}
	if hints.CreatedAt != nil {
		data.CreatedAt = *hints.CreatedAt
	}

	hasAmount := false
	if hints.Amount != nil {
		data.Amount = *hints.Amount
		hasAmount = true
	}

	if s.txFetcher != nil {
		remote, err := s.txFetcher.GetTransactionByID(ctx, transactionID)
		if err != nil {
			s.logger.DebugContext(ctx, "transaction-service fetch failed; using hints fallback", "transactionId", transactionID, "error", err)
		} else if remote != nil {
			if remote.ID > 0 {
				data.TransactionID = remote.ID
			}
			if remote.FromUserID != nil {
				data.FromUserID = remote.FromUserID
			}
			if remote.ToUserID != nil {
				data.ToUserID = remote.ToUserID
			}
			data.Amount = remote.Amount
			hasAmount = true
			if remote.Status != "" {
				data.Status = remote.Status
			}
			if remote.CreatedAt != nil {
				data.CreatedAt = *remote.CreatedAt
			}
		}
	}

	if !hasAmount {
		return nil, domain.ErrReceiptNotFound
	}
	if data.Currency == "" {
		data.Currency = "VES"
	}
	if data.Status == "" {
		data.Status = "SUCCESS"
	}
	if data.CreatedAt.IsZero() {
		data.CreatedAt = time.Now().UTC()
	}

	return s.pdfGen.GenerateTransactionReceiptPDF(ctx, data)
}

// Wait blocks until all in-flight async statement generation goroutines finish or ctx expires.
func (s *WorkerService) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
