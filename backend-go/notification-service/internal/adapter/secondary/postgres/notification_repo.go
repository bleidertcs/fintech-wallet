package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var _ port.NotificationRepository = (*NotificationRepository)(nil)

// NotificationModel maps directly to notificationdb.notifications.
type NotificationModel struct {
	ID         int64           `gorm:"column:id;primaryKey;autoIncrement"`
	UserID     int64           `gorm:"column:user_id;index;not null"`
	Type       string          `gorm:"column:type;type:varchar(50);not null"`
	Message    string          `gorm:"column:message;type:text;not null"`
	Amount     decimal.Decimal `gorm:"column:amount;type:decimal(15,2);not null"`
	FromUserID *int64          `gorm:"column:from_user_id"`
	Read       bool            `gorm:"column:is_read;not null;default:false"`
	CreatedAt  time.Time       `gorm:"column:created_at;autoCreateTime"`
}

func (NotificationModel) TableName() string {
	return "notifications"
}

// NotificationRepository implements port.NotificationRepository with GORM v2.
type NotificationRepository struct {
	db *gorm.DB
}

// NewNotificationRepository constructs a GORM-backed NotificationRepository.
func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func (r *NotificationRepository) Save(ctx context.Context, n *domain.Notification) (*domain.Notification, error) {
	m := NotificationModel{
		UserID:     n.UserID,
		Type:       n.Type,
		Message:    n.Message,
		Amount:     n.Amount.Round(2),
		FromUserID: n.FromUserID,
		Read:       n.Read,
		CreatedAt:  n.CreatedAt,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return nil, fmt.Errorf("inserting notification: %w", err)
	}
	return toDomain(&m), nil
}

func (r *NotificationRepository) FindByUserID(ctx context.Context, userID int64) ([]*domain.Notification, error) {
	var models []NotificationModel
	if err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("querying notifications for user %d: %w", userID, err)
	}

	out := make([]*domain.Notification, 0, len(models))
	for i := range models {
		out = append(out, toDomain(&models[i]))
	}
	return out, nil
}

func (r *NotificationRepository) MarkAsRead(ctx context.Context, id int64) (*domain.Notification, error) {
	res := r.db.WithContext(ctx).
		Model(&NotificationModel{}).
		Where("id = ?", id).
		Update("is_read", true)
	if res.Error != nil {
		return nil, fmt.Errorf("marking notification %d read: %w", id, res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotificationNotFound
	}

	var m NotificationModel
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, fmt.Errorf("reloading notification %d: %w", id, err)
	}
	return toDomain(&m), nil
}

func (r *NotificationRepository) GetUnreadCount(ctx context.Context, userID int64) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).
		Model(&NotificationModel{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Count(&count).Error; err != nil {
		return 0, fmt.Errorf("counting unread notifications for user %d: %w", userID, err)
	}
	return count, nil
}

func toDomain(m *NotificationModel) *domain.Notification {
	return &domain.Notification{
		ID:         m.ID,
		UserID:     m.UserID,
		Type:       m.Type,
		Message:    m.Message,
		Amount:     m.Amount.Round(2),
		FromUserID: m.FromUserID,
		Read:       m.Read,
		CreatedAt:  m.CreatedAt,
	}
}
