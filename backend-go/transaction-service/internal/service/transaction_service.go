package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/port"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	idemProcessingTTL = 60 * time.Second
	idemProcessedTTL  = 24 * time.Hour
	defaultCurrency   = "VES"
	defaultQRTTL      = 300
	minQRTTL          = 30
	maxQRTTL          = 1800
)

// TransactionService implements port.TransactionService with strict SDD parity.
type TransactionService struct {
	repo      port.TransactionRepository
	users     port.UserServiceClient
	idemStore port.IdempotencyStore
	qrStore   port.QRIntentStore
	notifier  port.OutboxNotifier
	logger    *slog.Logger
}

// NewTransactionService constructs a TransactionService using manual DI.
func NewTransactionService(
	repo port.TransactionRepository,
	users port.UserServiceClient,
	idemStore port.IdempotencyStore,
	qrStore port.QRIntentStore,
	notifier port.OutboxNotifier,
	logger *slog.Logger,
) *TransactionService {
	if logger == nil {
		logger = slog.Default()
	}
	return &TransactionService{
		repo:      repo,
		users:     users,
		idemStore: idemStore,
		qrStore:   qrStore,
		notifier:  notifier,
		logger:    logger,
	}
}

// TransferMoney executes the unified CQRS TransferMoney pipeline (SDD Section 3.2).
func (s *TransactionService) TransferMoney(ctx context.Context, cmd domain.TransferCommand) (domain.Transaction, error) {
	startedAt := time.Now()
	metrics := telemetry.Metrics()
	// 1. Validate inputs
	if cmd.FromUserID <= 0 || cmd.ToUserID <= 0 {
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "fromUserId y toUserId deben ser enteros positivos")
	}
	if !cmd.Amount.IsPositive() {
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "El monto debe ser positivo")
	}
	if cmd.FromUserID == cmd.ToUserID {
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "No puedes realizar una transferencia a ti mismo")
	}

	finalKey := strings.TrimSpace(cmd.IdempotencyKey)
	redisLockHeld := false

	// Conditional release ensures failed transfers do not trap idempotency keys for 60s.
	defer func() {
		if redisLockHeld && s.idemStore != nil && finalKey != "" {
			relCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if err := s.idemStore.Release(relCtx, finalKey); err != nil {
				s.logger.WarnContext(relCtx, "failed to release redis idempotency lock", "key", finalKey, "error", err)
			}
		}
	}()

	// 2. Idempotency check (PostgreSQL durable record + Redis NX lock)
	if finalKey != "" {
		exists, err := s.repo.IdempotencyExists(ctx, cmd.FromUserID, finalKey)
		if err != nil {
			s.logger.WarnContext(ctx, "postgres idempotency lookup failed", "key", finalKey, "error", err)
		} else if exists {
			metrics.RecordIdempotencyConflict(ctx)
			return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "Solicitud duplicada procesada previamente")
		}

		if s.idemStore != nil {
			acquired, err := s.idemStore.Acquire(ctx, finalKey, idemProcessingTTL)
			if err != nil {
				// Graceful fallback to PostgreSQL UNIQUE (user_id, key) when Redis is unavailable.
				s.logger.WarnContext(ctx, "redis idempotency unavailable; relying on postgres unique constraint", "key", finalKey, "error", err)
			} else if !acquired {
				metrics.RecordIdempotencyConflict(ctx)
				return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "Solicitud duplicada procesada previamente")
			} else {
				redisLockHeld = true
			}
		}
	}

	// 3. Verify sender via gRPC
	sender, err := s.users.GetUserByID(ctx, cmd.FromUserID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.Transaction{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Usuario origen id=%d no encontrado", cmd.FromUserID))
		}
		return domain.Transaction{}, domain.NewAppError(http.StatusInternalServerError, "Error consultando usuario origen")
	}
	if sender.Balance.LessThan(cmd.Amount) {
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, fmt.Sprintf("Saldo insuficiente (%s Bs.)", sender.Balance.StringFixed(2)))
	}

	// 4. Verify recipient via gRPC
	if _, err := s.users.GetUserByID(ctx, cmd.ToUserID); err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.Transaction{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Usuario destino id=%d no encontrado", cmd.ToUserID))
		}
		return domain.Transaction{}, domain.NewAppError(http.StatusInternalServerError, "Error consultando usuario destino")
	}

	// 4.5. Validate and atomically consume dynamic QR intent (if provided)
	qrIntentID := strings.TrimSpace(cmd.QRIntentID)
	if qrIntentID != "" {
		if s.qrStore == nil {
			return domain.Transaction{}, domain.NewAppError(http.StatusNotFound, "Código QR dinámico no encontrado, expirado o ya utilizado")
		}
		intent, err := s.qrStore.Get(ctx, qrIntentID)
		if err != nil {
			return domain.Transaction{}, domain.NewAppError(http.StatusNotFound, "Código QR dinámico no encontrado, expirado o ya utilizado")
		}
		if intent.RecipientID != cmd.ToUserID {
			return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "El código QR no corresponde al destinatario indicado")
		}
		if intent.Amount != nil && !intent.Amount.Equal(cmd.Amount) {
			return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, fmt.Sprintf("El código QR exige un monto exacto de %s", intent.Amount.StringFixed(2)))
		}
		if _, err := s.qrStore.Consume(ctx, qrIntentID); err != nil {
			return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "El código QR dinámico ya fue utilizado o ha expirado")
		}
	}

	// 5. Atomic debit on sender
	debitOK, _, err := s.users.UpdateBalance(ctx, cmd.FromUserID, cmd.Amount.Neg())
	if err != nil || !debitOK {
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "Error débito: saldo insuficiente o falla concurrente")
	}

	// 6. Credit recipient + SAGA compensation on failure
	creditOK, _, err := s.users.UpdateBalance(ctx, cmd.ToUserID, cmd.Amount)
	if err != nil || !creditOK {
		s.compensateDebit(ctx, cmd.FromUserID, cmd.Amount)
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "Error al acreditar cuenta de destino; transferencia revertida")
	}

	// 7. Persist transaction + outbox event + optional idempotency record in a single SQL transaction
	now := time.Now().UTC()
	txIDPlaceholder := uuid.NewString()
	correlationID := strings.TrimSpace(cmd.CorrelationID)
	if correlationID == "" {
		correlationID = uuid.NewString()
	}

	currency := sender.Currency
	if currency == "" {
		currency = defaultCurrency
	}

	txRecord := domain.Transaction{
		FromUserID: cmd.FromUserID,
		ToUserID:   cmd.ToUserID,
		Amount:     cmd.Amount,
		Status:     domain.TxStatusSuccess,
		CreatedAt:  now,
	}

	amtFloat, _ := cmd.Amount.Float64()
	dualEvent := domain.DualTransferEvent{
		EventID:       uuid.NewString(),
		EventType:     "TransferCompletedV1",
		Version:       1,
		OccurredAt:    now.Format(time.RFC3339),
		Producer:      "transaction-service",
		CorrelationID: correlationID,
		TransactionID: txIDPlaceholder,
		FromUser:      cmd.FromUserID,
		ToUser:        cmd.ToUserID,
		Amount:        amtFloat,
		Currency:      currency,
		Data: domain.TransferEventData{
			TransactionID: txIDPlaceholder,
			FromUser:      cmd.FromUserID,
			ToUser:        cmd.ToUserID,
			Amount:        amtFloat,
			Currency:      currency,
		},
	}
	payloadBytes, err := json.Marshal(dualEvent)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("marshal outbox event: %w", err)
	}

	outbox := domain.OutboxEvent{
		ID:            uuid.NewString(),
		AggregateType: domain.AggregateTransaction,
		AggregateID:   "0",
		EventType:     domain.EventTypeTransfer,
		Payload:       payloadBytes,
		Status:        domain.OutboxStatusPending,
		CreatedAt:     now,
	}

	var idem *domain.IdempotencyRecord
	if finalKey != "" {
		reqHash := hashTransferCommand(cmd)
		idem = &domain.IdempotencyRecord{
			ID:          uuid.NewString(),
			UserID:      cmd.FromUserID,
			Key:         finalKey,
			RequestHash: reqHash,
			Status:      domain.IdemStatusCompleted,
			CreatedAt:   now,
		}
	}

	committed, err := s.repo.CommitTransfer(ctx, txRecord, outbox, idem)
	if err != nil {
		if errors.Is(err, domain.ErrDuplicateIdem) {
			s.compensateDebit(ctx, cmd.FromUserID, cmd.Amount)
			if ok, _, revErr := s.users.UpdateBalance(context.WithoutCancel(ctx), cmd.ToUserID, cmd.Amount.Neg()); revErr != nil || !ok {
				s.logger.ErrorContext(ctx, "critical: failed to reverse recipient credit after duplicate commit",
					"alert", "SAGA_COMPENSATION_EXHAUSTED",
					"toUserId", cmd.ToUserID,
					"amount", cmd.Amount.StringFixed(2),
					"error", revErr,
				)
			}
			return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, "Solicitud duplicada procesada previamente")
		}
		// Compensate remote balances if local commit unexpectedly fails.
		s.compensateDebit(ctx, cmd.FromUserID, cmd.Amount)
		if ok, _, revErr := s.users.UpdateBalance(context.WithoutCancel(ctx), cmd.ToUserID, cmd.Amount.Neg()); revErr != nil || !ok {
			s.logger.ErrorContext(ctx, "critical: failed to reverse recipient credit after commit failure",
				"alert", "SAGA_COMPENSATION_EXHAUSTED",
				"toUserId", cmd.ToUserID,
				"amount", cmd.Amount.StringFixed(2),
				"error", revErr,
			)
		}
		return domain.Transaction{}, fmt.Errorf("commit transfer: %w", err)
	}

	// 8. Commit succeeded: mark Redis idempotency PROCESSED (do NOT release lock!) and notify outbox relay.
	redisLockHeld = false
	if s.idemStore != nil && finalKey != "" {
		procCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := s.idemStore.MarkProcessed(procCtx, finalKey, idemProcessedTTL); err != nil {
			s.logger.WarnContext(procCtx, "failed to mark redis idempotency processed", "key", finalKey, "error", err)
		}
	}
	if s.notifier != nil {
		s.notifier.Notify()
	}
	metrics.RecordTransfer(ctx, "success", currency, amtFloat, float64(time.Since(startedAt).Milliseconds()))

	return committed, nil
}

func (s *TransactionService) compensateDebit(ctx context.Context, userID int64, amount decimal.Decimal) {
	compCtx := context.WithoutCancel(ctx)
	backoff := 50 * time.Millisecond
	for attempt := 1; attempt <= 3; attempt++ {
		ok, _, err := s.users.UpdateBalance(compCtx, userID, amount)
		if err == nil && ok {
			telemetry.Metrics().RecordSagaCompensation(compCtx, "recovered")
			s.logger.InfoContext(compCtx, "SAGA compensation succeeded", "userId", userID, "amount", amount.StringFixed(2), "attempt", attempt)
			return
		}
		s.logger.ErrorContext(compCtx, "SAGA compensation attempt failed", "userId", userID, "attempt", attempt, "error", err)
		time.Sleep(backoff)
		backoff *= 2
	}
	telemetry.Metrics().RecordSagaCompensation(compCtx, "exhausted")
	s.logger.ErrorContext(compCtx, "critical: SAGA compensation exhausted all retries; manual reconciliation required",
		"alert", "SAGA_COMPENSATION_EXHAUSTED",
		"userId", userID,
		"amount", amount.StringFixed(2),
	)
}

func hashTransferCommand(cmd domain.TransferCommand) string {
	canonical := fmt.Sprintf("%d:%d:%s:%s:%s",
		cmd.FromUserID,
		cmd.ToUserID,
		cmd.Amount.StringFixed(2),
		strings.TrimSpace(cmd.Description),
		strings.TrimSpace(cmd.QRIntentID),
	)
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

// GetTransactionByID returns a single transaction or 404 AppError.
func (s *TransactionService) GetTransactionByID(ctx context.Context, id int64) (domain.Transaction, error) {
	tx, err := s.repo.FindTransactionByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrTxNotFound) {
			return domain.Transaction{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Transacción id=%d no encontrada", id))
		}
		return domain.Transaction{}, err
	}
	return tx, nil
}

// GetTransactionsByUser returns all transactions for a user (empty slice if none).
func (s *TransactionService) GetTransactionsByUser(ctx context.Context, userID int64) ([]domain.Transaction, error) {
	txs, err := s.repo.FindTransactionsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if txs == nil {
		return []domain.Transaction{}, nil
	}
	return txs, nil
}

// GetAllTransactions returns all transactions ordered newest first (empty slice if none).
func (s *TransactionService) GetAllTransactions(ctx context.Context) ([]domain.Transaction, error) {
	txs, err := s.repo.FindAllTransactions(ctx)
	if err != nil {
		return nil, err
	}
	if txs == nil {
		return []domain.Transaction{}, nil
	}
	return txs, nil
}

// CreateMoneyRequest validates both users and inserts a PENDING money request.
func (s *TransactionService) CreateMoneyRequest(ctx context.Context, cmd domain.CreateMoneyRequestCommand) (domain.MoneyRequest, error) {
	if cmd.RequesterID <= 0 || cmd.TargetID <= 0 {
		return domain.MoneyRequest{}, domain.NewAppError(http.StatusBadRequest, "requesterId y targetId deben ser enteros positivos")
	}
	if !cmd.Amount.IsPositive() {
		return domain.MoneyRequest{}, domain.NewAppError(http.StatusBadRequest, "El monto debe ser positivo")
	}
	if cmd.RequesterID == cmd.TargetID {
		return domain.MoneyRequest{}, domain.NewAppError(http.StatusBadRequest, "No puedes solicitar dinero a ti mismo")
	}

	if _, err := s.users.GetUserByID(ctx, cmd.RequesterID); err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.MoneyRequest{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Usuario solicitante id=%d no encontrado", cmd.RequesterID))
		}
		return domain.MoneyRequest{}, domain.NewAppError(http.StatusInternalServerError, "Error consultando usuario solicitante")
	}
	if _, err := s.users.GetUserByID(ctx, cmd.TargetID); err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.MoneyRequest{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Usuario destino id=%d no encontrado", cmd.TargetID))
		}
		return domain.MoneyRequest{}, domain.NewAppError(http.StatusInternalServerError, "Error consultando usuario destino")
	}

	var msg *string
	if cmd.Message != nil && strings.TrimSpace(*cmd.Message) != "" {
		trimmed := strings.TrimSpace(*cmd.Message)
		msg = &trimmed
	}

	return s.repo.CreateMoneyRequest(ctx, domain.MoneyRequest{
		RequesterID: cmd.RequesterID,
		TargetID:    cmd.TargetID,
		Amount:      cmd.Amount,
		Message:     msg,
		Status:      domain.RequestStatusPending,
		CreatedAt:   time.Now().UTC(),
	})
}

// GetMoneyRequestsByUser returns money requests for a user (empty slice if none).
func (s *TransactionService) GetMoneyRequestsByUser(ctx context.Context, userID int64) ([]domain.MoneyRequest, error) {
	reqs, err := s.repo.FindMoneyRequestsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if reqs == nil {
		return []domain.MoneyRequest{}, nil
	}
	return reqs, nil
}

// AcceptMoneyRequest executes the canonical TransferMoney pipeline (target -> requester)
// and only transitions status to ACCEPTED if the transfer succeeds.
func (s *TransactionService) AcceptMoneyRequest(ctx context.Context, requestID int64, correlationID string) (domain.Transaction, error) {
	req, err := s.repo.FindMoneyRequestByID(ctx, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrRequestNotFound) {
			return domain.Transaction{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Solicitud de dinero id=%d no encontrada", requestID))
		}
		return domain.Transaction{}, err
	}
	if req.Status != domain.RequestStatusPending {
		return domain.Transaction{}, domain.NewAppError(http.StatusBadRequest, fmt.Sprintf("La solicitud de dinero ya ha sido procesada (%s)", req.Status))
	}

	tx, err := s.TransferMoney(ctx, domain.TransferCommand{
		FromUserID:    req.TargetID,
		ToUserID:      req.RequesterID,
		Amount:        req.Amount,
		CorrelationID: correlationID,
	})
	if err != nil {
		return domain.Transaction{}, err
	}

	if _, err := s.repo.UpdateMoneyRequestStatus(ctx, requestID, domain.RequestStatusPending, domain.RequestStatusAccept); err != nil {
		s.logger.ErrorContext(ctx, "failed to update money request status to ACCEPTED", "requestId", requestID, "error", err)
	}
	return tx, nil
}

// RejectMoneyRequest transitions a PENDING money request to REJECTED.
func (s *TransactionService) RejectMoneyRequest(ctx context.Context, requestID int64) (domain.MoneyRequest, error) {
	req, err := s.repo.FindMoneyRequestByID(ctx, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrRequestNotFound) {
			return domain.MoneyRequest{}, domain.NewAppError(http.StatusNotFound, fmt.Sprintf("Solicitud de dinero id=%d no encontrada", requestID))
		}
		return domain.MoneyRequest{}, err
	}
	if req.Status != domain.RequestStatusPending {
		return domain.MoneyRequest{}, domain.NewAppError(http.StatusBadRequest, fmt.Sprintf("La solicitud de dinero ya ha sido procesada (%s)", req.Status))
	}

	return s.repo.UpdateMoneyRequestStatus(ctx, requestID, domain.RequestStatusPending, domain.RequestStatusReject)
}

// CreateQRIntent creates a single-use dynamic QR payment intent in Redis (or memory fallback).
func (s *TransactionService) CreateQRIntent(ctx context.Context, cmd domain.CreateQRIntentCommand) (domain.QRIntent, error) {
	if cmd.RecipientID <= 0 {
		return domain.QRIntent{}, domain.NewAppError(http.StatusBadRequest, "recipientId debe ser un entero positivo")
	}
	if cmd.Amount != nil && !cmd.Amount.IsPositive() {
		return domain.QRIntent{}, domain.NewAppError(http.StatusBadRequest, "El monto debe ser positivo")
	}

	ttlSec := cmd.TTLSeconds
	if ttlSec <= 0 {
		ttlSec = defaultQRTTL
	} else if ttlSec < minQRTTL {
		ttlSec = minQRTTL
	} else if ttlSec > maxQRTTL {
		ttlSec = maxQRTTL
	}

	currency := strings.ToUpper(strings.TrimSpace(cmd.Currency))
	if currency == "" {
		currency = defaultCurrency
	}

	var desc *string
	if cmd.Description != nil && strings.TrimSpace(*cmd.Description) != "" {
		trimmed := strings.TrimSpace(*cmd.Description)
		desc = &trimmed
	}

	now := time.Now().UTC()
	intent := domain.QRIntent{
		IntentID:    uuid.NewString(),
		RecipientID: cmd.RecipientID,
		Amount:      cmd.Amount,
		Currency:    currency,
		Description: desc,
		SingleUse:   true,
		CreatedAt:   now,
		ExpiresAt:   now.Add(time.Duration(ttlSec) * time.Second),
	}

	if err := s.qrStore.Save(ctx, intent, time.Duration(ttlSec)*time.Second); err != nil {
		return domain.QRIntent{}, fmt.Errorf("save qr intent: %w", err)
	}
	return intent, nil
}

// GetQRIntent fetches an active dynamic QR payment intent or returns 404.
func (s *TransactionService) GetQRIntent(ctx context.Context, intentID string) (domain.QRIntent, error) {
	id := strings.TrimSpace(intentID)
	if id == "" {
		return domain.QRIntent{}, domain.NewAppError(http.StatusNotFound, "Código QR dinámico no encontrado, expirado o ya utilizado")
	}
	intent, err := s.qrStore.Get(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrQRIntentNotFound) {
			return domain.QRIntent{}, domain.NewAppError(http.StatusNotFound, "Código QR dinámico no encontrado, expirado o ya utilizado")
		}
		return domain.QRIntent{}, err
	}
	return intent, nil
}

// FormatTransactionID is a small helper kept for consistency with outbox aggregate IDs.
func FormatTransactionID(id int64) string {
	return strconv.FormatInt(id, 10)
}
