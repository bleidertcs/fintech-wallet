package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type transactionModel struct {
	ID         int64           `gorm:"column:id;primaryKey;autoIncrement"`
	FromUserID int64           `gorm:"column:from_user_id;not null"`
	ToUserID   int64           `gorm:"column:to_user_id;not null"`
	Amount     decimal.Decimal `gorm:"column:amount;type:numeric(15,2);not null"`
	Status     string          `gorm:"column:status;type:varchar(50);not null;default:'SUCCESS'"`
	CreatedAt  time.Time       `gorm:"column:created_at;autoCreateTime"`
}

func (transactionModel) TableName() string { return "transactions" }

func (m transactionModel) toDomain() domain.Transaction {
	return domain.Transaction{
		ID:         m.ID,
		FromUserID: m.FromUserID,
		ToUserID:   m.ToUserID,
		Amount:     m.Amount,
		Status:     m.Status,
		CreatedAt:  m.CreatedAt,
	}
}

type moneyRequestModel struct {
	ID          int64           `gorm:"column:id;primaryKey;autoIncrement"`
	RequesterID int64           `gorm:"column:requester_id;not null"`
	TargetID    int64           `gorm:"column:target_id;not null"`
	Amount      decimal.Decimal `gorm:"column:amount;type:numeric(15,2);not null"`
	Message     *string         `gorm:"column:message;type:varchar(255)"`
	Status      string          `gorm:"column:status;type:varchar(50);not null;default:'PENDING'"`
	CreatedAt   time.Time       `gorm:"column:created_at;autoCreateTime"`
}

func (moneyRequestModel) TableName() string { return "money_requests" }

func (m moneyRequestModel) toDomain() domain.MoneyRequest {
	return domain.MoneyRequest{
		ID:          m.ID,
		RequesterID: m.RequesterID,
		TargetID:    m.TargetID,
		Amount:      m.Amount,
		Message:     m.Message,
		Status:      m.Status,
		CreatedAt:   m.CreatedAt,
	}
}

type outboxEventModel struct {
	ID            string     `gorm:"column:id;primaryKey;type:varchar(36)"`
	AggregateType string     `gorm:"column:aggregate_type;type:varchar(100);not null"`
	AggregateID   string     `gorm:"column:aggregate_id;type:varchar(100);not null"`
	EventType     string     `gorm:"column:event_type;type:varchar(100);not null"`
	Payload       string     `gorm:"column:payload;type:jsonb;not null"`
	Status        string     `gorm:"column:status;type:varchar(50);not null;default:'PENDING'"`
	CreatedAt     time.Time  `gorm:"column:created_at;autoCreateTime"`
	ProcessedAt   *time.Time `gorm:"column:processed_at"`
}

func (outboxEventModel) TableName() string { return "outbox_events" }

func (m outboxEventModel) toDomain() domain.OutboxEvent {
	return domain.OutboxEvent{
		ID:            m.ID,
		AggregateType: m.AggregateType,
		AggregateID:   m.AggregateID,
		EventType:     m.EventType,
		Payload:       []byte(m.Payload),
		Status:        m.Status,
		CreatedAt:     m.CreatedAt,
		ProcessedAt:   m.ProcessedAt,
	}
}

type idempotencyRecordModel struct {
	ID          string    `gorm:"column:id;primaryKey;type:varchar(36)"`
	UserID      int64     `gorm:"column:user_id;not null;uniqueIndex:user_key_unique"`
	Key         string    `gorm:"column:key;type:varchar(255);not null;uniqueIndex:user_key_unique"`
	RequestHash string    `gorm:"column:request_hash;type:varchar(255)"`
	Response    *string   `gorm:"column:response;type:jsonb"`
	Status      string    `gorm:"column:status;type:varchar(50);not null;default:'COMPLETED'"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (idempotencyRecordModel) TableName() string { return "idempotency_records" }

// TransactionRepository implements port.TransactionRepository using GORM v2.
type TransactionRepository struct {
	db *gorm.DB
}

// NewTransactionRepository constructs a GORM-backed TransactionRepository.
func NewTransactionRepository(db *gorm.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// CommitTransfer atomically inserts transaction, outbox event, and optional idempotency record.
func (r *TransactionRepository) CommitTransfer(
	ctx context.Context,
	tx domain.Transaction,
	outbox domain.OutboxEvent,
	idem *domain.IdempotencyRecord,
) (domain.Transaction, error) {
	var created domain.Transaction

	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		txModel := transactionModel{
			FromUserID: tx.FromUserID,
			ToUserID:   tx.ToUserID,
			Amount:     tx.Amount,
			Status:     tx.Status,
			CreatedAt:  tx.CreatedAt,
		}
		if err := dbTx.Create(&txModel).Error; err != nil {
			return fmt.Errorf("insert transaction: %w", err)
		}
		created = txModel.toDomain()
		txIDStr := strconv.FormatInt(created.ID, 10)

		// Patch transactionId inside the dual Kafka envelope payload with the persisted DB ID.
		payload := outbox.Payload
		var ev domain.DualTransferEvent
		if err := json.Unmarshal(payload, &ev); err == nil {
			ev.TransactionID = txIDStr
			ev.Data.TransactionID = txIDStr
			if patched, err := json.Marshal(ev); err == nil {
				payload = patched
			}
		}

		outboxModel := outboxEventModel{
			ID:            outbox.ID,
			AggregateType: outbox.AggregateType,
			AggregateID:   txIDStr,
			EventType:     outbox.EventType,
			Payload:       string(payload),
			Status:        outbox.Status,
			CreatedAt:     outbox.CreatedAt,
		}
		if err := dbTx.Create(&outboxModel).Error; err != nil {
			return fmt.Errorf("insert outbox event: %w", err)
		}

		if idem != nil {
			respJSON, _ := json.Marshal(created.ToDTO())
			respStr := string(respJSON)
			idemModel := idempotencyRecordModel{
				ID:          idem.ID,
				UserID:      idem.UserID,
				Key:         idem.Key,
				RequestHash: idem.RequestHash,
				Response:    &respStr,
				Status:      idem.Status,
				CreatedAt:   idem.CreatedAt,
			}
			if err := dbTx.Create(&idemModel).Error; err != nil {
				if isUniqueViolation(err) {
					return domain.ErrDuplicateIdem
				}
				return fmt.Errorf("insert idempotency record: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return domain.Transaction{}, err
	}
	return created, nil
}

// FindTransactionByID loads a single transaction by primary key.
func (r *TransactionRepository) FindTransactionByID(ctx context.Context, id int64) (domain.Transaction, error) {
	var m transactionModel
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Transaction{}, domain.ErrTxNotFound
		}
		return domain.Transaction{}, fmt.Errorf("find transaction %d: %w", id, err)
	}
	return m.toDomain(), nil
}

// FindTransactionsByUser returns transactions where the user is sender or recipient (newest first).
func (r *TransactionRepository) FindTransactionsByUser(ctx context.Context, userID int64) ([]domain.Transaction, error) {
	var models []transactionModel
	if err := r.db.WithContext(ctx).
		Where("from_user_id = ? OR to_user_id = ?", userID, userID).
		Order("created_at DESC").
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list transactions for user %d: %w", userID, err)
	}
	result := make([]domain.Transaction, 0, len(models))
	for _, m := range models {
		result = append(result, m.toDomain())
	}
	return result, nil
}

// FindAllTransactions returns all transactions ordered newest first.
func (r *TransactionRepository) FindAllTransactions(ctx context.Context) ([]domain.Transaction, error) {
	var models []transactionModel
	if err := r.db.WithContext(ctx).Order("created_at DESC").Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list all transactions: %w", err)
	}
	result := make([]domain.Transaction, 0, len(models))
	for _, m := range models {
		result = append(result, m.toDomain())
	}
	return result, nil
}

// IdempotencyExists checks if (user_id, key) already exists in idempotency_records.
func (r *TransactionRepository) IdempotencyExists(ctx context.Context, userID int64, key string) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).
		Model(&idempotencyRecordModel{}).
		Where("user_id = ? AND key = ?", userID, key).
		Count(&count).Error; err != nil {
		return false, fmt.Errorf("check idempotency record: %w", err)
	}
	return count > 0, nil
}

// CreateMoneyRequest inserts a new PENDING money request.
func (r *TransactionRepository) CreateMoneyRequest(ctx context.Context, req domain.MoneyRequest) (domain.MoneyRequest, error) {
	m := moneyRequestModel{
		RequesterID: req.RequesterID,
		TargetID:    req.TargetID,
		Amount:      req.Amount,
		Message:     req.Message,
		Status:      req.Status,
		CreatedAt:   req.CreatedAt,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return domain.MoneyRequest{}, fmt.Errorf("insert money request: %w", err)
	}
	return m.toDomain(), nil
}

// FindMoneyRequestByID loads a money request by ID.
func (r *TransactionRepository) FindMoneyRequestByID(ctx context.Context, id int64) (domain.MoneyRequest, error) {
	var m moneyRequestModel
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.MoneyRequest{}, domain.ErrRequestNotFound
		}
		return domain.MoneyRequest{}, fmt.Errorf("find money request %d: %w", id, err)
	}
	return m.toDomain(), nil
}

// FindMoneyRequestsByUser returns money requests where user is requester or target (newest first).
func (r *TransactionRepository) FindMoneyRequestsByUser(ctx context.Context, userID int64) ([]domain.MoneyRequest, error) {
	var models []moneyRequestModel
	if err := r.db.WithContext(ctx).
		Where("requester_id = ? OR target_id = ?", userID, userID).
		Order("created_at DESC").
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list money requests for user %d: %w", userID, err)
	}
	result := make([]domain.MoneyRequest, 0, len(models))
	for _, m := range models {
		result = append(result, m.toDomain())
	}
	return result, nil
}

// UpdateMoneyRequestStatus conditionally transitions a money request from expectedStatus to newStatus.
func (r *TransactionRepository) UpdateMoneyRequestStatus(ctx context.Context, id int64, expectedStatus, newStatus string) (domain.MoneyRequest, error) {
	res := r.db.WithContext(ctx).
		Model(&moneyRequestModel{}).
		Where("id = ? AND status = ?", id, expectedStatus).
		Update("status", newStatus)
	if res.Error != nil {
		return domain.MoneyRequest{}, fmt.Errorf("update money request %d: %w", id, res.Error)
	}
	return r.FindMoneyRequestByID(ctx, id)
}

// ClaimPendingOutboxEvents atomically locks up to limit PENDING/FAILED rows using
// FOR UPDATE SKIP LOCKED and marks them PROCESSING within the same transaction
// so competing replicas cannot claim the same event after commit.
func (r *TransactionRepository) ClaimPendingOutboxEvents(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	var events []domain.OutboxEvent
	err := r.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		var models []outboxEventModel
		if err := dbTx.
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status IN ?", []string{domain.OutboxStatusPending, domain.OutboxStatusFailed}).
			Order("created_at ASC").
			Limit(limit).
			Find(&models).Error; err != nil {
			return err
		}
		if len(models) == 0 {
			events = []domain.OutboxEvent{}
			return nil
		}

		ids := make([]string, 0, len(models))
		events = make([]domain.OutboxEvent, 0, len(models))
		for _, m := range models {
			ids = append(ids, m.ID)
			ev := m.toDomain()
			ev.Status = domain.OutboxStatusProcessing
			events = append(events, ev)
		}

		if err := dbTx.
			Model(&outboxEventModel{}).
			Where("id IN ?", ids).
			Update("status", domain.OutboxStatusProcessing).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("claim outbox events: %w", err)
	}
	return events, nil
}

// MarkOutboxPublished marks an outbox event as PUBLISHED with processed_at timestamp.
func (r *TransactionRepository) MarkOutboxPublished(ctx context.Context, id string) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&outboxEventModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":       domain.OutboxStatusPub,
			"processed_at": now,
		}).Error
}

// MarkOutboxFailed marks an outbox event as FAILED for subsequent retry.
func (r *TransactionRepository) MarkOutboxFailed(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).
		Model(&outboxEventModel{}).
		Where("id = ?", id).
		Update("status", domain.OutboxStatusFailed).Error
}

func isUniqueViolation(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") || strings.Contains(msg, "unique constraint") || strings.Contains(msg, "duplicate key")
}
