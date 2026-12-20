package httpadapter

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/port"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
)

// UserProfileDTO serializes exact JSON numeric types expected by frontend/ (SDD INV-01).
type UserProfileDTO struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	Balance    float64 `json:"balance"`
	DailyLimit float64 `json:"dailyLimit"`
	Currency   string  `json:"currency"`
}

// CreateUserProfileRequest matches NestJS CreateUserProfileDto.
type CreateUserProfileRequest struct {
	Name           string           `json:"name"`
	Email          string           `json:"email"`
	InitialBalance *decimal.Decimal `json:"initialBalance,omitempty"`
	Balance        *decimal.Decimal `json:"balance,omitempty"`
}

// UpdateBalanceRequest matches NestJS UpdateBalanceDto.
type UpdateBalanceRequest struct {
	Amount *decimal.Decimal `json:"amount,omitempty"`
}

// UpdateSettingsRequest matches NestJS UpdateSettingsDto.
type UpdateSettingsRequest struct {
	DailyLimit *decimal.Decimal `json:"dailyLimit,omitempty"`
	Currency   *string          `json:"currency,omitempty"`
}

// Handler exposes REST endpoints for user-service with 1:1 NestJS parity.
type Handler struct {
	svc port.UserService
}

// NewHandler creates an HTTP REST adapter for user-service.
func NewHandler(svc port.UserService) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts all /users/* routes on the chi router.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "User Service Go"})
	})

	r.Route("/users", func(r chi.Router) {
		r.Get("/health", h.Health)
		r.Get("/", h.GetAllProfiles)
		r.Post("/", h.CreateProfile)
		r.Post("/profile", h.CreateProfile)
		r.Get("/profile/by-email/{email}", h.GetProfileByEmail)
		r.Get("/profile/{id}", h.GetProfileByID)
		r.Put("/profile/{id}/balance", h.UpdateBalance)
		r.Put("/profile/{id}/settings", h.UpdateSettings)
		r.Get("/{id}", h.GetProfileByID)
		r.Put("/{id}/balance", h.UpdateBalance)
		r.Put("/{id}/settings", h.UpdateSettings)
	})
}

func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":    "OK",
		"service":   "user-service",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) GetAllProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.svc.GetAllProfiles(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Error al listar perfiles")
		return
	}

	out := make([]UserProfileDTO, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, toDTO(p))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) CreateProfile(w http.ResponseWriter, r *http.Request) {
	var req CreateUserProfileRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Email) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name y email son requeridos")
		return
	}

	initialBalance := decimal.Zero
	if req.InitialBalance != nil {
		initialBalance = *req.InitialBalance
	} else if req.Balance != nil {
		initialBalance = *req.Balance
	}

	profile, err := h.svc.CreateProfile(r.Context(), port.CreateProfileInput{
		Name:           req.Name,
		Email:          req.Email,
		InitialBalance: initialBalance,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toDTO(profile))
}

func (h *Handler) GetProfileByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "id debe ser un entero valido")
		return
	}

	profile, err := h.svc.GetProfileByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(profile))
}

func (h *Handler) GetProfileByEmail(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(chi.URLParam(r, "email"))
	if email == "" {
		httpx.WriteError(w, http.StatusBadRequest, "email es requerido")
		return
	}

	profile, err := h.svc.GetProfileByEmail(r.Context(), email)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(profile))
}

func (h *Handler) UpdateBalance(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "id debe ser un entero valido")
		return
	}

	var amount *decimal.Decimal
	if r.ContentLength > 0 {
		var req UpdateBalanceRequest
		if err := httpx.DecodeStrictJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		amount = req.Amount
	}

	if amount == nil {
		if rawQuery := strings.TrimSpace(r.URL.Query().Get("amount")); rawQuery != "" {
			parsed, err := decimal.NewFromString(rawQuery)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "El monto (amount) es invalido")
				return
			}
			amount = &parsed
		}
	}

	if amount == nil {
		httpx.WriteError(w, http.StatusBadRequest, "El monto (amount) es requerido en el body o query param")
		return
	}

	result, err := h.svc.UpdateBalance(r.Context(), id, *amount)
	if err != nil && result == nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Error al actualizar saldo")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success": result.Success,
		"message": result.Message,
	})
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "id debe ser un entero valido")
		return
	}

	var req UpdateSettingsRequest
	if r.ContentLength > 0 {
		if err := httpx.DecodeStrictJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if req.DailyLimit == nil {
		if raw := strings.TrimSpace(r.URL.Query().Get("dailyLimit")); raw != "" {
			parsed, err := decimal.NewFromString(raw)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "dailyLimit invalido")
				return
			}
			req.DailyLimit = &parsed
		}
	}

	if req.Currency == nil {
		if raw := strings.TrimSpace(r.URL.Query().Get("currency")); raw != "" {
			req.Currency = &raw
		}
	}

	profile, err := h.svc.UpdateSettings(r.Context(), id, port.UpdateSettingsInput{
		DailyLimit: req.DailyLimit,
		Currency:   req.Currency,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(profile))
}

func parseIDParam(r *http.Request, name string) (int64, error) {
	raw := chi.URLParam(r, name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.ErrInvalidInput
	}
	return id, nil
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		httpx.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrInvalidInput), errors.Is(err, domain.ErrInsufficientBalance):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "Error interno del servidor")
	}
}

func toDTO(p *domain.UserProfile) UserProfileDTO {
	balanceFloat, _ := p.Balance.Round(2).Float64()
	limitFloat, _ := p.DailyLimit.Round(2).Float64()
	return UserProfileDTO{
		ID:         p.ID,
		Name:       p.Name,
		Email:      p.Email,
		Balance:    balanceFloat,
		DailyLimit: limitFloat,
		Currency:   p.Currency,
	}
}
