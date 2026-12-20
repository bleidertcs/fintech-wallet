package httpadapter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

type stubNotifSvc struct {
	port.NotificationService
}

func (stubNotifSvc) GetUserNotifications(_ context.Context, _ int64) ([]*domain.Notification, error) {
	return make([]*domain.Notification, 0), nil
}

func (stubNotifSvc) GetUnreadCount(_ context.Context, _ int64) (int64, error) {
	return 3, nil
}

func (stubNotifSvc) MarkAsRead(_ context.Context, id int64) (*domain.Notification, error) {
	if id == 999 {
		return nil, domain.ErrNotificationNotFound
	}
	return &domain.Notification{ID: id, UserID: 1, Type: "TRANSFER_RECEIVED", Read: true}, nil
}

func TestHTTPHandler_RoutesAndEmptySlice(t *testing.T) {
	r := chi.NewRouter()
	NewHandler(stubNotifSvc{}).RegisterRoutes(r)

	for _, path := range []string{"/notifications/user/1", "/notifications/1"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "[]", strings.TrimSpace(rec.Body.String()))
	}

	for _, path := range []string{"/notifications/unread-count/1", "/notifications/1/unread-count"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"unreadCount":3`)
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/notifications/999/read", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/notifications/5/read", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"read":true`)
}
