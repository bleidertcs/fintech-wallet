package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memRepo struct {
	mu      sync.Mutex
	nextJob int64
	nextLog int64
	jobs    map[int64]domain.StatementJob
	logs    []domain.AuditLog
}

func newMemRepo() *memRepo {
	return &memRepo{
		nextJob: 1,
		nextLog: 1,
		jobs:    make(map[int64]domain.StatementJob),
	}
}

func (r *memRepo) CreateJob(_ context.Context, userID int64) (domain.StatementJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.nextJob
	r.nextJob++
	job := domain.StatementJob{
		ID:        id,
		UserID:    userID,
		Status:    domain.JobStatusPending,
		CreatedAt: time.Now().UTC(),
	}
	r.jobs[id] = job
	return job, nil
}

func (r *memRepo) FindJobByID(_ context.Context, jobID int64) (domain.StatementJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[jobID]
	if !ok {
		return domain.StatementJob{}, domain.ErrJobNotFound
	}
	return job, nil
}

func (r *memRepo) FindJobsByUserID(_ context.Context, userID int64) ([]domain.StatementJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.StatementJob
	for _, j := range r.jobs {
		if j.UserID == userID {
			out = append(out, j)
		}
	}
	return out, nil
}

func (r *memRepo) UpdateJobStatus(_ context.Context, jobID int64, status string, pdfPath, errorMessage *string) (domain.StatementJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[jobID]
	if !ok {
		return domain.StatementJob{}, domain.ErrJobNotFound
	}
	job.Status = status
	if pdfPath != nil {
		job.PDFPath = pdfPath
	}
	if errorMessage != nil {
		job.ErrorMessage = errorMessage
	}
	if status == domain.JobStatusCompleted || status == domain.JobStatusFailed {
		now := time.Now().UTC()
		job.CompletedAt = &now
	}
	r.jobs[jobID] = job
	return job, nil
}

func (r *memRepo) CreateAuditLog(_ context.Context, entry domain.AuditLog) (domain.AuditLog, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry.ID = r.nextLog
	r.nextLog++
	r.logs = append(r.logs, entry)
	return entry, nil
}

func (r *memRepo) FindAuditLogsByUserID(_ context.Context, userID int64) ([]domain.AuditLog, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.AuditLog
	for _, l := range r.logs {
		if (l.FromUserID != nil && *l.FromUserID == userID) || (l.ToUserID != nil && *l.ToUserID == userID) {
			out = append(out, l)
		}
	}
	return out, nil
}

type stubPDFGen struct {
	dir         string
	stmtErr     error
	receiptData domain.TransactionReceiptData
}

func (g *stubPDFGen) StatementsDir() string { return g.dir }

func (g *stubPDFGen) GenerateStatementPDF(_ context.Context, jobID, _ int64) (string, error) {
	if g.stmtErr != nil {
		return "", g.stmtErr
	}
	fp := filepath.Join(g.dir, "statement_job_test.pdf")
	if err := os.WriteFile(fp, []byte("%PDF-1.4\n"), 0o600); err != nil {
		return "", err
	}
	return fp, nil
}

func (g *stubPDFGen) GenerateTransactionReceiptPDF(_ context.Context, data domain.TransactionReceiptData) ([]byte, error) {
	g.receiptData = data
	return []byte("%PDF-1.4\nreceipt"), nil
}

type stubTxFetcher struct {
	tx  *domain.RemoteTransaction
	err error
}

func (f *stubTxFetcher) GetTransactionByID(_ context.Context, _ int64) (*domain.RemoteTransaction, error) {
	return f.tx, f.err
}

func TestRequestStatement_CompletesAsync(t *testing.T) {
	dir := t.TempDir()
	repo := newMemRepo()
	svc := NewWorkerService(repo, &stubPDFGen{dir: dir}, nil, nil)

	job, err := svc.RequestStatement(context.Background(), 42)
	require.NoError(t, err)
	assert.Equal(t, domain.JobStatusPending, job.Status)

	require.NoError(t, svc.Wait(context.Background()))

	done, err := svc.GetJob(context.Background(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.JobStatusCompleted, done.Status)
	require.NotNil(t, done.PDFPath)

	resolved, err := svc.ResolveStatementPDFPath(context.Background(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, *done.PDFPath, resolved)
}

func TestRequestStatement_MarksFailedOnPDFError(t *testing.T) {
	repo := newMemRepo()
	svc := NewWorkerService(repo, &stubPDFGen{dir: t.TempDir(), stmtErr: errors.New("disk full")}, nil, nil)

	job, err := svc.RequestStatement(context.Background(), 7)
	require.NoError(t, err)
	require.NoError(t, svc.Wait(context.Background()))

	failed, err := svc.GetJob(context.Background(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.JobStatusFailed, failed.Status)
	require.NotNil(t, failed.ErrorMessage)
	assert.Contains(t, *failed.ErrorMessage, "disk full")
}

func TestResolveStatementPDFPath_BlocksTraversal(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.pdf")
	require.NoError(t, os.WriteFile(outside, []byte("%PDF"), 0o600))

	repo := newMemRepo()
	job, err := repo.CreateJob(context.Background(), 1)
	require.NoError(t, err)
	_, err = repo.UpdateJobStatus(context.Background(), job.ID, domain.JobStatusCompleted, &outside, nil)
	require.NoError(t, err)

	svc := NewWorkerService(repo, &stubPDFGen{dir: dir}, nil, nil)
	_, err = svc.ResolveStatementPDFPath(context.Background(), job.ID)
	assert.ErrorIs(t, err, domain.ErrStatementMissing)
}

func TestGenerateTransactionReceipt_UsesRemoteAndFallback(t *testing.T) {
	fromID := int64(10)
	toID := int64(20)
	remoteAmt := decimal.RequireFromString("125.50")

	pdfGen := &stubPDFGen{dir: t.TempDir()}
	svc := NewWorkerService(newMemRepo(), pdfGen, &stubTxFetcher{
		tx: &domain.RemoteTransaction{
			ID:         99,
			FromUserID: &fromID,
			ToUserID:   &toID,
			Amount:     remoteAmt,
			Status:     "SUCCESS",
		},
	}, nil)

	buf, err := svc.GenerateTransactionReceipt(context.Background(), 99, domain.TransactionReceiptHints{
		FromName: "Alice",
		ToName:   "Bob",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, buf)
	assert.True(t, pdfGen.receiptData.Amount.Equal(remoteAmt))
	assert.Equal(t, "Alice", pdfGen.receiptData.FromName)
	assert.Equal(t, "VES", pdfGen.receiptData.Currency)

	// Remote unreachable + no amount hint -> ErrReceiptNotFound
	svcOffline := NewWorkerService(newMemRepo(), pdfGen, &stubTxFetcher{err: errors.New("timeout")}, nil)
	_, err = svcOffline.GenerateTransactionReceipt(context.Background(), 99, domain.TransactionReceiptHints{})
	assert.ErrorIs(t, err, domain.ErrReceiptNotFound)

	// Remote unreachable + amount hint -> succeeds
	hintAmt := decimal.RequireFromString("50.00")
	buf, err = svcOffline.GenerateTransactionReceipt(context.Background(), 99, domain.TransactionReceiptHints{
		Amount:   &hintAmt,
		Currency: "USD",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, buf)
	assert.Equal(t, "USD", pdfGen.receiptData.Currency)
}

func TestEmptySlicesReturned(t *testing.T) {
	svc := NewWorkerService(newMemRepo(), &stubPDFGen{dir: t.TempDir()}, nil, nil)

	jobs, err := svc.GetJobsByUser(context.Background(), 999)
	require.NoError(t, err)
	assert.NotNil(t, jobs)
	assert.Empty(t, jobs)

	logs, err := svc.GetAuditLogsForUser(context.Background(), 999)
	require.NoError(t, err)
	assert.NotNil(t, logs)
	assert.Empty(t, logs)
}
