package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/port"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
)

// Handler exposes transaction-service REST endpoints with strict SDD parity.
type Handler struct {
	svc port.TransactionService
}

// NewHandler creates a new HTTP handler for transaction-service.
func NewHandler(svc port.TransactionService) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts all /transactions/* endpoints onto the chi router.
// Route ordering ensures static segments (/all, /health, /user/*, /qr-intent/*, /requests/*)
// are matched before /{id}.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/transactions", func(tr chi.Router) {
		tr.Get("/health", h.GetHealth)
		tr.Post("/transfer", h.Transfer)
		tr.Get("/all", h.GetAllTransactions)
		tr.Get("/user/{userId}", h.GetTransactionsByUser)

		tr.Post("/qr-intent", h.CreateQRIntent)
		tr.Get("/qr-intent/{intentId}", h.GetQRIntent)

		tr.Post("/request", h.CreateMoneyRequest)
		tr.Get("/requests/{userId}", h.GetMoneyRequestsByUser)
		tr.Put("/requests/{id}/accept", h.AcceptMoneyRequest)
		tr.Put("/requests/{id}/reject", h.RejectMoneyRequest)

		tr.Get("/{id}", h.GetTransactionByID)
	})
}

// GetHealth handles GET /transactions/health.
func (h *Handler) GetHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "OK",
		"service":   "transaction-service",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

type transferRequestBody struct {
	FromUserID     *int64          `json:"fromUserId"`
	ToUserID       *int64          `json:"toUserId"`
	SourceUserID   *int64          `json:"sourceUserId"`
	TargetUserID   *int64          `json:"targetUserId"`
	Amount         json.RawMessage `json:"amount"`
	Description    *string         `json:"description"`
	IdempotencyKey *string         `json:"idempotencyKey"`
	QRIntentID     *string         `json:"qrIntentId"`
}

// Transfer handles POST /transactions/transfer (HTTP 200 OK on success, SDD Section 3.2).
func (h *Handler) Transfer(w http.ResponseWriter, r *http.Request) {
	var body transferRequestBody
	if err := decodeStrictJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Payload JSON inválido o contiene campos no permitidos")
		return
	}

	var fromID, toID int64
	if body.FromUserID != nil {
		fromID = *body.FromUserID
	} else if body.SourceUserID != nil {
		fromID = *body.SourceUserID
	}
	if body.ToUserID != nil {
		toID = *body.ToUserID
	} else if body.TargetUserID != nil {
		toID = *body.TargetUserID
	}

	amount, err := parseDecimalJSON(body.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, "El monto debe ser un número válido")
		return
	}

	idemKey := strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
	if idemKey == "" && body.IdempotencyKey != nil {
		idemKey = strings.TrimSpace(*body.IdempotencyKey)
	}

	desc := ""
	if body.Description != nil {
		desc = *body.Description
	}
	qrID := ""
	if body.QRIntentID != nil {
		qrID = *body.QRIntentID
	}

	tx, err := h.svc.TransferMoney(r.Context(), domain.TransferCommand{
		FromUserID:     fromID,
		ToUserID:       toID,
		Amount:         amount,
		Description:    desc,
		IdempotencyKey: idemKey,
		QRIntentID:     qrID,
		CorrelationID:  strings.TrimSpace(r.Header.Get("X-Correlation-Id")),
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tx.ToDTO())
}

// GetTransactionsByUser handles GET /transactions/user/{userId}.
func (h *Handler) GetTransactionsByUser(w http.ResponseWriter, r *http.Request) {
	userID, err := parsePositiveInt64(chi.URLParam(r, "userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "userId debe ser un entero positivo")
		return
	}

	txs, err := h.svc.GetTransactionsByUser(r.Context(), userID)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	dtos := make([]domain.TransferResponseDTO, 0, len(txs))
	for _, tx := range txs {
		dtos = append(dtos, tx.ToDTO())
	}
	writeJSON(w, http.StatusOK, dtos)
}

// GetAllTransactions handles GET /transactions/all.
func (h *Handler) GetAllTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := h.svc.GetAllTransactions(r.Context())
	if err != nil {
		handleServiceError(w, err)
		return
	}
	dtos := make([]domain.TransferResponseDTO, 0, len(txs))
	for _, tx := range txs {
		dtos = append(dtos, tx.ToDTO())
	}
	writeJSON(w, http.StatusOK, dtos)
}

// GetTransactionByID handles GET /transactions/{id}.
func (h *Handler) GetTransactionByID(w http.ResponseWriter, r *http.Request) {
	id, err := parsePositiveInt64(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "id debe ser un entero positivo")
		return
	}

	tx, err := h.svc.GetTransactionByID(r.Context(), id)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tx.ToDTO())
}

type createQRIntentBody struct {
	RecipientID int64           `json:"recipientId"`
	Amount      json.RawMessage `json:"amount"`
	Currency    string          `json:"currency"`
	Description *string         `json:"description"`
	TTLSeconds  int             `json:"ttlSeconds"`
}

// CreateQRIntent handles POST /transactions/qr-intent (HTTP 201 Created).
func (h *Handler) CreateQRIntent(w http.ResponseWriter, r *http.Request) {
	var body createQRIntentBody
	if err := decodeStrictJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Payload JSON inválido o contiene campos no permitidos")
		return
	}

	var amt *decimal.Decimal
	if trimmed := strings.TrimSpace(string(body.Amount)); trimmed != "" && trimmed != "null" {
		d, err := parseDecimalJSON(body.Amount)
		if err != nil {
			writeError(w, http.StatusBadRequest, "El monto debe ser un número válido")
			return
		}
		amt = &d
	}

	intent, err := h.svc.CreateQRIntent(r.Context(), domain.CreateQRIntentCommand{
		RecipientID: body.RecipientID,
		Amount:      amt,
		Currency:    body.Currency,
		Description: body.Description,
		TTLSeconds:  body.TTLSeconds,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, intent.ToDTO())
}

// GetQRIntent handles GET /transactions/qr-intent/{intentId}.
func (h *Handler) GetQRIntent(w http.ResponseWriter, r *http.Request) {
	intentID := chi.URLParam(r, "intentId")
	intent, err := h.svc.GetQRIntent(r.Context(), intentID)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, intent.ToDTO())
}

type createMoneyRequestBody struct {
	RequesterID int64           `json:"requesterId"`
	TargetID    int64           `json:"targetId"`
	Amount      json.RawMessage `json:"amount"`
	Message     *string         `json:"message"`
}

// CreateMoneyRequest handles POST /transactions/request (HTTP 201 Created).
func (h *Handler) CreateMoneyRequest(w http.ResponseWriter, r *http.Request) {
	var body createMoneyRequestBody
	if err := decodeStrictJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Payload JSON inválido o contiene campos no permitidos")
		return
	}

	amount, err := parseDecimalJSON(body.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, "El monto debe ser un número válido")
		return
	}

	req, err := h.svc.CreateMoneyRequest(r.Context(), domain.CreateMoneyRequestCommand{
		RequesterID: body.RequesterID,
		TargetID:    body.TargetID,
		Amount:      amount,
		Message:     body.Message,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, req.ToDTO())
}

// GetMoneyRequestsByUser handles GET /transactions/requests/{userId}.
func (h *Handler) GetMoneyRequestsByUser(w http.ResponseWriter, r *http.Request) {
	userID, err := parsePositiveInt64(chi.URLParam(r, "userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "userId debe ser un entero positivo")
		return
	}

	reqs, err := h.svc.GetMoneyRequestsByUser(r.Context(), userID)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	dtos := make([]domain.MoneyRequestDTO, 0, len(reqs))
	for _, req := range reqs {
		dtos = append(dtos, req.ToDTO())
	}
	writeJSON(w, http.StatusOK, dtos)
}

// AcceptMoneyRequest handles PUT /transactions/requests/{id}/accept (HTTP 200 OK).
func (h *Handler) AcceptMoneyRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parsePositiveInt64(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "id debe ser un entero positivo")
		return
	}

	tx, err := h.svc.AcceptMoneyRequest(r.Context(), id, strings.TrimSpace(r.Header.Get("X-Correlation-Id")))
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tx.ToDTO())
}

// RejectMoneyRequest handles PUT /transactions/requests/{id}/reject (HTTP 200 OK).
func (h *Handler) RejectMoneyRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parsePositiveInt64(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "id debe ser un entero positivo")
		return
	}

	req, err := h.svc.RejectMoneyRequest(r.Context(), id)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req.ToDTO())
}

func decodeStrictJSON(body io.Reader, dst any) error {
	if body == nil {
		return domain.ErrInvalidRequestBody
	}
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return domain.ErrInvalidRequestBody
	}
	return nil
}

func parseDecimalJSON(raw json.RawMessage) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return decimal.Zero, errors.New("amount is required")
	}
	trimmed = strings.Trim(trimmed, `"`)
	return decimal.NewFromString(trimmed)
}

func parsePositiveInt64(raw string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("invalid id")
	}
	return n, nil
}

func handleServiceError(w http.ResponseWriter, err error) {
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		writeError(w, appErr.StatusCode, appErr.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"statusCode": status,
		"message":    message,
		"error":      domain.ErrorText(status),
	})
}
