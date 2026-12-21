package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/port"
)

// OutboxRelay polls outbox_events (FOR UPDATE SKIP LOCKED via repository) and publishes to Kafka.
type OutboxRelay struct {
	repo      port.TransactionRepository
	publisher port.EventPublisher
	topic     string
	interval  time.Duration
	batchSize int
	notifyCh  chan struct{}
	logger    *slog.Logger
}

// NewOutboxRelay constructs an OutboxRelay worker.
func NewOutboxRelay(
	repo port.TransactionRepository,
	publisher port.EventPublisher,
	topic string,
	logger *slog.Logger,
) *OutboxRelay {
	if logger == nil {
		logger = slog.Default()
	}
	if topic == "" {
		topic = "transfer_completed"
	}
	return &OutboxRelay{
		repo:      repo,
		publisher: publisher,
		topic:     topic,
		interval:  3 * time.Second,
		batchSize: 20,
		notifyCh:  make(chan struct{}, 1),
		logger:    logger,
	}
}

// Notify triggers an immediate non-blocking drain cycle.
func (r *OutboxRelay) Notify() {
	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
}

// Run loops until ctx is canceled.
func (r *OutboxRelay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-r.notifyCh:
			r.FlushOnce(ctx)
		case <-ticker.C:
			r.FlushOnce(ctx)
		}
	}
}

// FlushOnce claims up to batchSize pending/failed outbox events and publishes them to Kafka.
func (r *OutboxRelay) FlushOnce(ctx context.Context) {
	if r.publisher == nil {
		return
	}
	events, err := r.repo.ClaimPendingOutboxEvents(ctx, r.batchSize)
	if err != nil {
		r.logger.WarnContext(ctx, "outbox claim failed", "error", err)
		return
	}
	for _, ev := range events {
		key := extractFromUserKey(ev.Payload, ev.AggregateID)
		if err := r.publisher.Publish(ctx, r.topic, key, ev.Payload); err != nil {
			telemetry.Metrics().RecordOutboxEvent(ctx, "failed")
			r.logger.ErrorContext(ctx, "outbox publish failed", "eventId", ev.ID, "error", err)
			_ = r.repo.MarkOutboxFailed(ctx, ev.ID)
			continue
		}
		telemetry.Metrics().RecordOutboxEvent(ctx, "published")
		if err := r.repo.MarkOutboxPublished(ctx, ev.ID); err != nil {
			r.logger.WarnContext(ctx, "outbox mark published failed", "eventId", ev.ID, "error", err)
		}
	}
}

func extractFromUserKey(payload []byte, fallback string) string {
	var parsed domain.DualTransferEvent
	if err := json.Unmarshal(payload, &parsed); err == nil && parsed.FromUser > 0 {
		return strconv.FormatInt(parsed.FromUser, 10)
	}
	return fallback
}
