package httpadapter

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	"github.com/go-chi/chi/v5"
)

// NotificationDTO serializes exact JSON numeric types expected by frontend/.
type NotificationDTO struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"userId"`
	Type       string    `json:"type"`
	Message    string    `json:"message"`
	Amount     float64   `json:"amount"`
	FromUserID *int64    `json:"fromUserId,omitempty"`
	Read       bool      `json:"read"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Handler exposes REST endpoints for notification-service.
type Handler struct {
	svc port.NotificationService
}

// NewHandler constructs an HTTP REST adapter.
func NewHandler(svc port.NotificationService) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts both controller paths and frontend api.js aliases.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Notification Service Go"})
	})

	r.Route("/notifications", func(r chi.Router) {
		r.Get("/health", h.Health)
		r.Get("/user/{userId}", h.GetUserNotifications)
		r.Get("/unread-count/{userId}", h.GetUnreadCount)
		r.Get("/{userId}/unread-count", h.GetUnreadCount)
		r.Patch("/{id}/read", h.MarkAsRead)
		r.Put("/{id}/read", h.MarkAsRead)
		r.Get("/{userId}", h.GetUserNotifications)
	})
}

func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":    "OK",
		"service":   "notification-service",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) GetUserNotifications(w http.ResponseWriter, r *http.Request) {
	userID, err := parseID(r, "userId")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "userId debe ser un entero valido")
		return
	}
	items, err := h.svc.GetUserNotifications(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Error al obtener notificaciones")
		return
	}
	out := make([]NotificationDTO, 0, len(items))
	for _, n := range items {
		out = append(out, toDTO(n))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) MarkAsRead(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "id debe ser un entero valido")
		return
	}
	n, err := h.svc.MarkAsRead(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotificationNotFound) {
			httpx.WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "Error al marcar notificacion como leida")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(n))
}

func (h *Handler) GetUnreadCount(w http.ResponseWriter, r *http.Request) {
	userID, err := parseID(r, "userId")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "userId debe ser un entero valido")
		return
	}
	count, err := h.svc.GetUnreadCount(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Error al contar notificaciones no leidas")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int64{"unreadCount": count})
}

func parseID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func toDTO(n *domain.Notification) NotificationDTO {
	amountFloat, _ := n.Amount.Round(2).Float64()
	return NotificationDTO{
		ID:         n.ID,
		UserID:     n.UserID,
		Type:       n.Type,
		Message:    n.Message,
		Amount:     amountFloat,
		FromUserID: n.FromUserID,
		Read:       n.Read,
		CreatedAt:  n.CreatedAt,
	}
}
