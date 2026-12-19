package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type statementJobModel struct {
	ID           int64      `gorm:"column:id;primaryKey;autoIncrement"`
	UserID       int64      `gorm:"column:user_id;not null"`
	Status       string     `gorm:"column:status;type:varchar(50);not null;default:'PENDING'"`
	PDFPath      *string    `gorm:"column:pdf_path;type:varchar(255)"`
	ErrorMessage *string    `gorm:"column:error_message;type:text"`
	CreatedAt    time.Time  `gorm:"column:created_at;autoCreateTime"`
	CompletedAt  *time.Time `gorm:"column:completed_at"`
}

func (statementJobModel) TableName() string {
	return "statement_jobs"
}

func (m statementJobModel) toDomain() domain.StatementJob {
	return domain.StatementJob{
		ID:           m.ID,
		UserID:       m.UserID,
		Status:       m.Status,
		PDFPath:      m.PDFPath,
		ErrorMessage: m.ErrorMessage,
		CreatedAt:    m.CreatedAt,
		CompletedAt:  m.CompletedAt,
	}
}

type auditLogModel struct {
	ID         int64           `gorm:"column:id;primaryKey;autoIncrement"`
	FromUserID *int64          `gorm:"column:from_user_id"`
	ToUserID   *int64          `gorm:"column:to_user_id"`
	Amount     decimal.Decimal `gorm:"column:amount;type:numeric(15,2);not null;default:0"`
	EventType  string          `gorm:"column:event_type;type:varchar(100);not null"`
	Details    *string         `gorm:"column:details;type:text"`
	Timestamp  time.Time       `gorm:"column:timestamp;not null"`
}

func (auditLogModel) TableName() string {
	return "audit_logs"
}

func (m auditLogModel) toDomain() domain.AuditLog {
	return domain.AuditLog{
		ID:         m.ID,
		FromUserID: m.FromUserID,
		ToUserID:   m.ToUserID,
		Amount:     m.Amount,
		EventType:  m.EventType,
		Details:    m.Details,
		Timestamp:  m.Timestamp,
	}
}

// WorkerRepository implements port.WorkerRepository using GORM v2.
type WorkerRepository struct {
	db *gorm.DB
}

// NewWorkerRepository constructs a GORM-backed WorkerRepository.
func NewWorkerRepository(db *gorm.DB) *WorkerRepository {
	return &WorkerRepository{db: db}
}

// CreateJob inserts a new PENDING statement job row.
func (r *WorkerRepository) CreateJob(ctx context.Context, userID int64) (domain.StatementJob, error) {
	model := statementJobModel{
		UserID: userID,
		Status: domain.JobStatusPending,
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return domain.StatementJob{}, fmt.Errorf("insert statement job: %w", err)
	}
	return model.toDomain(), nil
}

// FindJobByID fetches a statement job by primary key.
func (r *WorkerRepository) FindJobByID(ctx context.Context, jobID int64) (domain.StatementJob, error) {
	var model statementJobModel
	if err := r.db.WithContext(ctx).First(&model, jobID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.StatementJob{}, domain.ErrJobNotFound
		}
		return domain.StatementJob{}, fmt.Errorf("find statement job %d: %w", jobID, err)
	}
	return model.toDomain(), nil
}

// FindJobsByUserID lists statement jobs for a user ordered by newest first.
func (r *WorkerRepository) FindJobsByUserID(ctx context.Context, userID int64) ([]domain.StatementJob, error) {
	var models []statementJobModel
	if err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list statement jobs for user %d: %w", userID, err)
	}

	result := make([]domain.StatementJob, 0, len(models))
	for _, m := range models {
		result = append(result, m.toDomain())
	}
	return result, nil
}

// UpdateJobStatus updates status, optional pdf path / error message, and completed_at when terminal.
func (r *WorkerRepository) UpdateJobStatus(
	ctx context.Context,
	jobID int64,
	status string,
	pdfPath *string,
	errorMessage *string,
) (domain.StatementJob, error) {
	updates := map[string]any{
		"status": status,
	}
	if pdfPath != nil {
		updates["pdf_path"] = *pdfPath
	}
	if errorMessage != nil {
		updates["error_message"] = *errorMessage
	}
	if status == domain.JobStatusCompleted || status == domain.JobStatusFailed {
		now := time.Now().UTC()
		updates["completed_at"] = now
	}

	res := r.db.WithContext(ctx).
		Model(&statementJobModel{}).
		Where("id = ?", jobID).
		Updates(updates)
	if res.Error != nil {
		return domain.StatementJob{}, fmt.Errorf("update statement job %d: %w", jobID, res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.StatementJob{}, domain.ErrJobNotFound
	}
	return r.FindJobByID(ctx, jobID)
}

// CreateAuditLog inserts an audit log row.
func (r *WorkerRepository) CreateAuditLog(ctx context.Context, entry domain.AuditLog) (domain.AuditLog, error) {
	ts := entry.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	model := auditLogModel{
		FromUserID: entry.FromUserID,
		ToUserID:   entry.ToUserID,
		Amount:     entry.Amount,
		EventType:  entry.EventType,
		Details:    entry.Details,
		Timestamp:  ts,
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return domain.AuditLog{}, fmt.Errorf("insert audit log: %w", err)
	}
	return model.toDomain(), nil
}

// FindAuditLogsByUserID lists audit logs where the user is either sender or recipient.
func (r *WorkerRepository) FindAuditLogsByUserID(ctx context.Context, userID int64) ([]domain.AuditLog, error) {
	var models []auditLogModel
	if err := r.db.WithContext(ctx).
		Where("from_user_id = ? OR to_user_id = ?", userID, userID).
		Order("timestamp DESC").
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list audit logs for user %d: %w", userID, err)
	}

	result := make([]domain.AuditLog, 0, len(models))
	for _, m := range models {
		result = append(result, m.toDomain())
	}
	return result, nil
}
