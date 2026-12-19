package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/port"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
)

// Handler exposes worker-service REST endpoints with NestJS/frontend parity.
type Handler struct {
	svc port.WorkerService
}

// NewHandler creates a new HTTP handler for worker-service.
func NewHandler(svc port.WorkerService) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts all /worker/* endpoints onto the chi router.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/worker", func(wr chi.Router) {
		wr.Get("/health", h.GetHealth)
		wr.Post("/statements/request", h.RequestStatement)
		wr.Get("/statements/user/{userId}", h.GetStatementsByUser)
		wr.Get("/statements/{jobId}", h.GetStatementStatus)
		wr.Get("/statements/{jobId}/download", h.DownloadStatement)
		wr.Get("/receipts/{transactionId}/pdf", h.DownloadTransactionReceipt)
		wr.Get("/audit/user/{userId}", h.GetAuditLogsByUser)
	})
}

// GetHealth handles GET /worker/health.
func (h *Handler) GetHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "OK",
		"service":   "worker-service",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

type requestStatementBody struct {
	UserID json.RawMessage `json:"userId"`
}

// RequestStatement handles POST /worker/statements/request.
func (h *Handler) RequestStatement(w http.ResponseWriter, r *http.Request) {
	var userID int64
	if r.Body != nil {
		var body requestStatementBody
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil && len(body.UserID) > 0 {
			if parsed, ok := parseFlexibleInt64(string(body.UserID)); ok {
				userID = parsed
			}
		}
	}
	if userID <= 0 {
		if q := strings.TrimSpace(r.URL.Query().Get("userId")); q != "" {
			if parsed, err := strconv.ParseInt(q, 10, 64); err == nil && parsed > 0 {
				userID = parsed
			}
		}
	}
	if userID <= 0 {
		writeError(w, http.StatusBadRequest, "userId es requerido en el body o query param")
		return
	}

	job, err := h.svc.RequestStatement(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, job)
}

// GetStatementStatus handles GET /worker/statements/{jobId}.
func (h *Handler) GetStatementStatus(w http.ResponseWriter, r *http.Request) {
	jobID, err := parsePositiveInt64(chi.URLParam(r, "jobId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "jobId debe ser un número")
		return
	}

	job, err := h.svc.GetJob(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, domain.ErrJobNotFound) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("Trabajo de extracto id %d no encontrado", jobID))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// GetStatementsByUser handles GET /worker/statements/user/{userId}.
func (h *Handler) GetStatementsByUser(w http.ResponseWriter, r *http.Request) {
	userID, err := parsePositiveInt64(chi.URLParam(r, "userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "userId debe ser un número")
		return
	}

	jobs, err := h.svc.GetJobsByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if jobs == nil {
		jobs = []domain.StatementJob{}
	}
	writeJSON(w, http.StatusOK, jobs)
}

// DownloadStatement handles GET /worker/statements/{jobId}/download.
func (h *Handler) DownloadStatement(w http.ResponseWriter, r *http.Request) {
	jobID, err := parsePositiveInt64(chi.URLParam(r, "jobId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "jobId debe ser un número")
		return
	}

	filePath, err := h.svc.ResolveStatementPDFPath(r.Context(), jobID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrJobNotFound):
			writeError(w, http.StatusNotFound, fmt.Sprintf("Trabajo de extracto id %d no encontrado", jobID))
		case errors.Is(err, domain.ErrJobNotReady):
			writeError(w, http.StatusBadRequest, "El extracto aún no está listo o falló su generación")
		case errors.Is(err, domain.ErrStatementMissing):
			writeError(w, http.StatusNotFound, "El archivo PDF no fue encontrado en el servidor")
		default:
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	pdfBytes, err := os.ReadFile(filePath)
	if err != nil {
		writeError(w, http.StatusNotFound, "El archivo PDF no fue encontrado en el servidor")
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="statement_job_%d.pdf"`, jobID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

// DownloadTransactionReceipt handles GET /worker/receipts/{transactionId}/pdf.
func (h *Handler) DownloadTransactionReceipt(w http.ResponseWriter, r *http.Request) {
	txID, err := parsePositiveInt64(chi.URLParam(r, "transactionId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "transactionId debe ser un número")
		return
	}

	q := r.URL.Query()
	var hints domain.TransactionReceiptHints
	if v, err := parsePositiveInt64(q.Get("fromUserId")); err == nil {
		hints.FromUserID = &v
	}
	if v, err := parsePositiveInt64(q.Get("toUserId")); err == nil {
		hints.ToUserID = &v
	}
	if raw := strings.TrimSpace(q.Get("amount")); raw != "" {
		if d, err := decimal.NewFromString(raw); err == nil {
			hints.Amount = &d
		}
	}
	hints.Currency = strings.TrimSpace(q.Get("currency"))
	hints.Status = strings.TrimSpace(q.Get("status"))
	hints.FromName = strings.TrimSpace(q.Get("fromName"))
	hints.ToName = strings.TrimSpace(q.Get("toName"))
	if raw := strings.TrimSpace(q.Get("createdAt")); raw != "" {
		if ts, err := time.Parse(time.RFC3339, raw); err == nil {
			hints.CreatedAt = &ts
		}
	}

	pdfBytes, err := h.svc.GenerateTransactionReceipt(r.Context(), txID, hints)
	if err != nil {
		if errors.Is(err, domain.ErrReceiptNotFound) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("Transacción #%d no encontrada para generar comprobante", txID))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="receipt_tx_%d.pdf"`, txID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

// GetAuditLogsByUser handles GET /worker/audit/user/{userId}.
func (h *Handler) GetAuditLogsByUser(w http.ResponseWriter, r *http.Request) {
	userID, err := parsePositiveInt64(chi.URLParam(r, "userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "userId debe ser un número")
		return
	}

	logs, err := h.svc.GetAuditLogsForUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	dtos := make([]domain.AuditLogDTO, 0, len(logs))
	for _, entry := range logs {
		dtos = append(dtos, entry.ToDTO())
	}
	writeJSON(w, http.StatusOK, dtos)
}

func parsePositiveInt64(raw string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("invalid id")
	}
	return n, nil
}

func parseFlexibleInt64(raw string) (int64, bool) {
	trimmed := strings.Trim(strings.TrimSpace(raw), `"`)
	if trimmed == "" || trimmed == "null" {
		return 0, false
	}
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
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
	})
}
