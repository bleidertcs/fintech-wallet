package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubWorkerService struct {
	job        domain.StatementJob
	jobs       []domain.StatementJob
	logs       []domain.AuditLog
	pdfPath    string
	pdfErr     error
	receiptBuf []byte
	receiptErr error
}

func (s *stubWorkerService) RequestStatement(_ context.Context, userID int64) (domain.StatementJob, error) {
	return domain.StatementJob{ID: 1, UserID: userID, Status: domain.JobStatusPending, CreatedAt: time.Now().UTC()}, nil
}

func (s *stubWorkerService) GetJob(_ context.Context, jobID int64) (domain.StatementJob, error) {
	if s.job.ID == 0 || s.job.ID != jobID {
		return domain.StatementJob{}, domain.ErrJobNotFound
	}
	return s.job, nil
}

func (s *stubWorkerService) GetJobsByUser(_ context.Context, _ int64) ([]domain.StatementJob, error) {
	return s.jobs, nil
}

func (s *stubWorkerService) ResolveStatementPDFPath(_ context.Context, _ int64) (string, error) {
	if s.pdfErr != nil {
		return "", s.pdfErr
	}
	return s.pdfPath, nil
}

func (s *stubWorkerService) GetAuditLogsForUser(_ context.Context, _ int64) ([]domain.AuditLog, error) {
	return s.logs, nil
}

func (s *stubWorkerService) RecordTransactionAudit(_ context.Context, fromUserID, toUserID *int64, amount decimal.Decimal, eventType, details string) (domain.AuditLog, error) {
	return domain.AuditLog{ID: 1, FromUserID: fromUserID, ToUserID: toUserID, Amount: amount, EventType: eventType, Details: &details}, nil
}

func (s *stubWorkerService) GenerateTransactionReceipt(_ context.Context, _ int64, _ domain.TransactionReceiptHints) ([]byte, error) {
	if s.receiptErr != nil {
		return nil, s.receiptErr
	}
	return s.receiptBuf, nil
}

func (s *stubWorkerService) Wait(_ context.Context) error { return nil }

func newTestRouter(svc *stubWorkerService) chi.Router {
	r := chi.NewRouter()
	NewHandler(svc).RegisterRoutes(r)
	return r
}

func TestWorkerRoutes(t *testing.T) {
	pdfFile := filepath.Join(t.TempDir(), "statement_job_1.pdf")
	require.NoError(t, os.WriteFile(pdfFile, []byte("%PDF-1.4\nstmt"), 0o600))

	fromID := int64(5)
	svc := &stubWorkerService{
		job:        domain.StatementJob{ID: 1, UserID: 5, Status: domain.JobStatusCompleted, PDFPath: &pdfFile},
		pdfPath:    pdfFile,
		receiptBuf: []byte("%PDF-1.4\nreceipt"),
		logs: []domain.AuditLog{
			{ID: 1, FromUserID: &fromID, Amount: decimal.RequireFromString("42.50"), EventType: domain.EventTransferCompleted, Timestamp: time.Now().UTC()},
		},
	}
	router := newTestRouter(svc)

	t.Run("GET /worker/health", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/worker/health", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("POST /worker/statements/request accepts string or number userId", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/worker/statements/request", bytes.NewBufferString(`{"userId":"5"}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusCreated, rec.Code)
	})

	t.Run("GET /worker/statements/user/{userId} returns empty array [] when nil", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/worker/statements/user/99", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "[]\n", rec.Body.String())
	})

	t.Run("GET /worker/statements/{jobId}/download streams pdf", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/worker/statements/1/download", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/pdf", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "statement_job_1.pdf")
		assert.True(t, bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")))
	})

	t.Run("GET /worker/receipts/{transactionId}/pdf streams receipt", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/worker/receipts/77/pdf?amount=10.00&currency=VES", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/pdf", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "receipt_tx_77.pdf")
	})

	t.Run("GET /worker/audit/user/{userId} serializes amount as JSON number", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/worker/audit/user/5", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var payload []map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
		require.Len(t, payload, 1)
		assert.Equal(t, float64(42.5), payload[0]["amount"])
	})
}
