package service

import (
	"context"
	"testing"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memNotifRepo struct {
	nextID int64
	items  []*domain.Notification
}

func (r *memNotifRepo) Save(_ context.Context, n *domain.Notification) (*domain.Notification, error) {
	c := *n
	r.nextID++
	c.ID = r.nextID
	r.items = append(r.items, &c)
	return &c, nil
}

func (r *memNotifRepo) FindByUserID(_ context.Context, userID int64) ([]*domain.Notification, error) {
	out := make([]*domain.Notification, 0)
	for _, n := range r.items {
		if n.UserID == userID {
			out = append(out, n)
		}
	}
	return out, nil
}

func (r *memNotifRepo) MarkAsRead(_ context.Context, id int64) (*domain.Notification, error) {
	for _, n := range r.items {
		if n.ID == id {
			n.Read = true
			return n, nil
		}
	}
	return nil, domain.ErrNotificationNotFound
}

func (r *memNotifRepo) GetUnreadCount(_ context.Context, userID int64) (int64, error) {
	var count int64
	for _, n := range r.items {
		if n.UserID == userID && !n.Read {
			count++
		}
	}
	return count, nil
}

type spyEmail struct {
	sentTo []string
}

func (e *spyEmail) SendEmail(_ context.Context, to, _, _ string) error {
	e.sentTo = append(e.sentTo, to)
	return nil
}

type stubProfiles struct{}

func (stubProfiles) GetUserProfile(_ context.Context, userID int64) (*domain.UserProfile, error) {
	if userID == 1 {
		return &domain.UserProfile{ID: 1, Name: "Alice", Email: "alice@fintech.com"}, nil
	}
	return &domain.UserProfile{ID: 2, Name: "Bob", Email: "bob@fintech.com"}, nil
}

func TestNotificationService_ProcessTransferNotification(t *testing.T) {
	repo := &memNotifRepo{}
	email := &spyEmail{}
	svc := NewNotificationService(repo, email, stubProfiles{}, nil)
	ctx := context.Background()

	err := svc.ProcessTransferNotification(ctx, domain.TransferCompletedEvent{
		FromUser: 1,
		ToUser:   2,
		Amount:   decimal.RequireFromString("250.75"),
	})
	require.NoError(t, err)
	require.Len(t, repo.items, 2)
	assert.Equal(t, "TRANSFER_SENT", repo.items[0].Type)
	assert.Equal(t, "TRANSFER_RECEIVED", repo.items[1].Type)
	assert.Contains(t, repo.items[0].Message, "Bs. 250.75")
	assert.Contains(t, repo.items[1].Message, "Alice")
	assert.ElementsMatch(t, []string{"alice@fintech.com", "bob@fintech.com"}, email.sentTo)

	unread, err := svc.GetUnreadCount(ctx, 2)
	require.NoError(t, err)
	assert.Equal(t, int64(1), unread)

	marked, err := svc.MarkAsRead(ctx, repo.items[1].ID)
	require.NoError(t, err)
	assert.True(t, marked.Read)

	unreadAfter, _ := svc.GetUnreadCount(ctx, 2)
	assert.Equal(t, int64(0), unreadAfter)
}
