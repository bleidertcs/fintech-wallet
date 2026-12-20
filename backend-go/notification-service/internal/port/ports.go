package port

import (
	"context"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
)

// NotificationService is the primary inbound port.
type NotificationService interface {
	ProcessTransferNotification(ctx context.Context, event domain.TransferCompletedEvent) error
	GetUserNotifications(ctx context.Context, userID int64) ([]*domain.Notification, error)
	MarkAsRead(ctx context.Context, id int64) (*domain.Notification, error)
	GetUnreadCount(ctx context.Context, userID int64) (int64, error)
}

// NotificationRepository persists notifications in PostgreSQL.
type NotificationRepository interface {
	Save(ctx context.Context, n *domain.Notification) (*domain.Notification, error)
	FindByUserID(ctx context.Context, userID int64) ([]*domain.Notification, error)
	MarkAsRead(ctx context.Context, id int64) (*domain.Notification, error)
	GetUnreadCount(ctx context.Context, userID int64) (int64, error)
}

// EmailSender dispatches transactional notification emails.
type EmailSender interface {
	SendEmail(ctx context.Context, to, subject, body string) error
}

// UserProfileClient fetches user display names and emails via gRPC.
type UserProfileClient interface {
	GetUserProfile(ctx context.Context, userID int64) (*domain.UserProfile, error)
}
