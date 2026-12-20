package domain

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// ErrNotificationNotFound indicates the requested notification does not exist.
var ErrNotificationNotFound = errors.New("Notificacion no encontrada")

// Notification represents a persisted user alert in notificationdb.notifications.
type Notification struct {
	ID         int64
	UserID     int64
	Type       string // TRANSFER_SENT | TRANSFER_RECEIVED
	Message    string
	Amount     decimal.Decimal
	FromUserID *int64
	Read       bool
	CreatedAt  time.Time
}

// TransferCompletedEvent carries normalized transfer event fields.
type TransferCompletedEvent struct {
	FromUser int64
	ToUser   int64
	Amount   decimal.Decimal
}

// UserProfile is the minimal contact info needed to personalize notifications and emails.
type UserProfile struct {
	ID    int64
	Name  string
	Email string
}
