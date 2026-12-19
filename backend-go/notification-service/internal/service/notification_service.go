package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
)

var _ port.NotificationService = (*NotificationService)(nil)

// NotificationService orchestrates notification persistence and best-effort email delivery.
type NotificationService struct {
	repo     port.NotificationRepository
	email    port.EmailSender
	profiles port.UserProfileClient
	logger   *slog.Logger
}

// NewNotificationService constructs a NotificationService.
func NewNotificationService(
	repo port.NotificationRepository,
	email port.EmailSender,
	profiles port.UserProfileClient,
	logger *slog.Logger,
) *NotificationService {
	if logger == nil {
		logger = slog.Default()
	}
	return &NotificationService{
		repo:     repo,
		email:    email,
		profiles: profiles,
		logger:   logger,
	}
}

func (s *NotificationService) ProcessTransferNotification(ctx context.Context, event domain.TransferCompletedEvent) error {
	var sender, receiver *domain.UserProfile
	if s.profiles != nil {
		if p, err := s.profiles.GetUserProfile(ctx, event.FromUser); err != nil {
			s.logger.WarnContext(ctx, "failed to fetch sender profile", "user_id", event.FromUser, "error", err)
		} else {
			sender = p
		}
		if p, err := s.profiles.GetUserProfile(ctx, event.ToUser); err != nil {
			s.logger.WarnContext(ctx, "failed to fetch receiver profile", "user_id", event.ToUser, "error", err)
		} else {
			receiver = p
		}
	}

	senderName := fmt.Sprintf("Usuario #%d", event.FromUser)
	senderEmail := ""
	if sender != nil {
		if sender.Name != "" {
			senderName = sender.Name
		}
		senderEmail = sender.Email
	}

	receiverName := fmt.Sprintf("Usuario #%d", event.ToUser)
	receiverEmail := ""
	if receiver != nil {
		if receiver.Name != "" {
			receiverName = receiver.Name
		}
		receiverEmail = receiver.Email
	}

	amountFixed := event.Amount.StringFixed(2)
	fromID := event.FromUser
	now := time.Now().UTC()

	// 1. Sender notification
	if _, err := s.repo.Save(ctx, &domain.Notification{
		UserID:     event.FromUser,
		Type:       "TRANSFER_SENT",
		Message:    fmt.Sprintf("Transferencia enviada: Enviaste Bs. %s a %s", amountFixed, receiverName),
		Amount:     event.Amount.Round(2),
		FromUserID: &fromID,
		Read:       false,
		CreatedAt:  now,
	}); err != nil {
		return fmt.Errorf("saving sender notification: %w", err)
	}

	// 2. Receiver notification
	if _, err := s.repo.Save(ctx, &domain.Notification{
		UserID:     event.ToUser,
		Type:       "TRANSFER_RECEIVED",
		Message:    fmt.Sprintf("Transferencia recibida: Recibiste Bs. %s de %s", amountFixed, senderName),
		Amount:     event.Amount.Round(2),
		FromUserID: &fromID,
		Read:       false,
		CreatedAt:  now,
	}); err != nil {
		return fmt.Errorf("saving receiver notification: %w", err)
	}

	// 3. Best-effort emails
	if s.email != nil && senderEmail != "" {
		body := fmt.Sprintf("Hola %s,\n\nTu transferencia por Bs. %s a %s (%s) fue realizada con exito.\n\nGracias por usar FinTech Wallet!",
			senderName, amountFixed, receiverName, nonEmpty(receiverEmail, "N/A"))
		if err := s.email.SendEmail(ctx, senderEmail, "Enviaste una transferencia", body); err != nil {
			s.logger.WarnContext(ctx, "failed to send sender email", "error", err)
		}
	}

	if s.email != nil && receiverEmail != "" {
		body := fmt.Sprintf("Hola %s,\n\nRecibiste una transferencia de Bs. %s de parte de %s (%s).\n\nGracias por usar FinTech Wallet!",
			receiverName, amountFixed, senderName, nonEmpty(senderEmail, "N/A"))
		if err := s.email.SendEmail(ctx, receiverEmail, "Recibiste una transferencia", body); err != nil {
			s.logger.WarnContext(ctx, "failed to send receiver email", "error", err)
		}
	}

	return nil
}

func (s *NotificationService) GetUserNotifications(ctx context.Context, userID int64) ([]*domain.Notification, error) {
	items, err := s.repo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("fetching notifications for user %d: %w", userID, err)
	}
	if items == nil {
		return make([]*domain.Notification, 0), nil
	}
	return items, nil
}

func (s *NotificationService) MarkAsRead(ctx context.Context, id int64) (*domain.Notification, error) {
	return s.repo.MarkAsRead(ctx, id)
}

func (s *NotificationService) GetUnreadCount(ctx context.Context, userID int64) (int64, error) {
	return s.repo.GetUnreadCount(ctx, userID)
}

func nonEmpty(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
