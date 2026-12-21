package telemetry

import (
	"context"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const meterName = "fintech-wallet"

// BusinessMetrics holds OpenTelemetry counters and histograms for FinTech Wallet domain events.
// All recording helpers are nil-safe and no-op when OTel is not exporting.
type BusinessMetrics struct {
	transfersTotal      metric.Int64Counter
	transferAmountTotal metric.Float64Counter
	transferDurationMs  metric.Float64Histogram
	idempotencyConflict metric.Int64Counter
	sagaCompensations   metric.Int64Counter
	outboxEventsTotal   metric.Int64Counter
	qrIntentsTotal      metric.Int64Counter
	authLoginsTotal     metric.Int64Counter
	authLockoutsTotal   metric.Int64Counter
	notificationsTotal  metric.Int64Counter
	workerPDFsTotal     metric.Int64Counter
	workerDLQTotal      metric.Int64Counter
}

var (
	defaultMetricsMu sync.RWMutex
	defaultMetrics   *BusinessMetrics
)

// NewBusinessMetrics creates domain metric instruments backed by the provided MeterProvider.
func NewBusinessMetrics(mp metric.MeterProvider) (*BusinessMetrics, error) {
	if mp == nil {
		mp = otel.GetMeterProvider()
	}
	m := mp.Meter(meterName)

	transfersTotal, err := m.Int64Counter("fintech_transfers_total", metric.WithDescription("Total transfers processed"))
	if err != nil {
		return nil, err
	}
	transferAmountTotal, err := m.Float64Counter("fintech_transfer_amount_total", metric.WithDescription("Cumulative transfer amount"))
	if err != nil {
		return nil, err
	}
	transferDurationMs, err := m.Float64Histogram("fintech_transfer_duration_ms", metric.WithUnit("ms"), metric.WithDescription("Transfer processing duration in ms"))
	if err != nil {
		return nil, err
	}
	idempotencyConflict, err := m.Int64Counter("fintech_idempotency_conflicts_total", metric.WithDescription("Duplicate idempotency requests rejected"))
	if err != nil {
		return nil, err
	}
	sagaCompensations, err := m.Int64Counter("fintech_saga_compensations_total", metric.WithDescription("SAGA compensation executions"))
	if err != nil {
		return nil, err
	}
	outboxEventsTotal, err := m.Int64Counter("fintech_outbox_events_total", metric.WithDescription("Outbox relay publish outcomes"))
	if err != nil {
		return nil, err
	}
	qrIntentsTotal, err := m.Int64Counter("fintech_qr_intents_total", metric.WithDescription("Dynamic QR intent lifecycle events"))
	if err != nil {
		return nil, err
	}
	authLoginsTotal, err := m.Int64Counter("fintech_auth_logins_total", metric.WithDescription("Authentication login attempts"))
	if err != nil {
		return nil, err
	}
	authLockoutsTotal, err := m.Int64Counter("fintech_auth_lockouts_total", metric.WithDescription("Account brute-force lockouts triggered"))
	if err != nil {
		return nil, err
	}
	notificationsTotal, err := m.Int64Counter("fintech_notifications_total", metric.WithDescription("Notifications dispatched"))
	if err != nil {
		return nil, err
	}
	workerPDFsTotal, err := m.Int64Counter("fintech_worker_pdfs_total", metric.WithDescription("PDF generation outcomes"))
	if err != nil {
		return nil, err
	}
	workerDLQTotal, err := m.Int64Counter("fintech_worker_dlq_total", metric.WithDescription("Messages routed to Kafka DLQ"))
	if err != nil {
		return nil, err
	}

	// Seed rare event counters with 0 so SigNoz dashboards do not report
	// "metric has never been received" before the first event occurs.
	seedCtx := context.Background()
	sagaCompensations.Add(seedCtx, 0, metric.WithAttributes(attribute.String("outcome", "recovered")))
	sagaCompensations.Add(seedCtx, 0, metric.WithAttributes(attribute.String("outcome", "exhausted")))
	authLockoutsTotal.Add(seedCtx, 0)
	workerPDFsTotal.Add(seedCtx, 0, metric.WithAttributes(attribute.String("type", "statement"), attribute.String("status", "completed")))
	workerPDFsTotal.Add(seedCtx, 0, metric.WithAttributes(attribute.String("type", "receipt"), attribute.String("status", "completed")))
	workerDLQTotal.Add(seedCtx, 0)

	return &BusinessMetrics{
		transfersTotal:      transfersTotal,
		transferAmountTotal: transferAmountTotal,
		transferDurationMs:  transferDurationMs,
		idempotencyConflict: idempotencyConflict,
		sagaCompensations:   sagaCompensations,
		outboxEventsTotal:   outboxEventsTotal,
		qrIntentsTotal:      qrIntentsTotal,
		authLoginsTotal:     authLoginsTotal,
		authLockoutsTotal:   authLockoutsTotal,
		notificationsTotal:  notificationsTotal,
		workerPDFsTotal:     workerPDFsTotal,
		workerDLQTotal:      workerDLQTotal,
	}, nil
}

// Metrics returns the lazily initialized global BusinessMetrics instance.
func Metrics() *BusinessMetrics {
	defaultMetricsMu.RLock()
	bm := defaultMetrics
	defaultMetricsMu.RUnlock()
	if bm != nil {
		return bm
	}
	defaultMetricsMu.Lock()
	defer defaultMetricsMu.Unlock()
	if defaultMetrics != nil {
		return defaultMetrics
	}
	created, err := NewBusinessMetrics(otel.GetMeterProvider())
	if err != nil {
		return &BusinessMetrics{}
	}
	defaultMetrics = created
	return defaultMetrics
}

// ResetDefaultMetrics replaces the global BusinessMetrics instance (used by Init and tests).
func ResetDefaultMetrics(bm *BusinessMetrics) {
	defaultMetricsMu.Lock()
	defer defaultMetricsMu.Unlock()
	defaultMetrics = bm
}

// RecordTransfer records transfer count, optional amount, and duration.
func (b *BusinessMetrics) RecordTransfer(ctx context.Context, status, currency string, amount float64, durationMs float64) {
	if b == nil || b.transfersTotal == nil {
		return
	}
	if currency == "" {
		currency = "VES"
	}
	attrs := metric.WithAttributes(
		attribute.String("status", status),
		attribute.String("currency", currency),
	)
	b.transfersTotal.Add(ctx, 1, attrs)
	if status == "success" && amount > 0 {
		b.transferAmountTotal.Add(ctx, amount, metric.WithAttributes(attribute.String("currency", currency)))
	}
	if durationMs >= 0 {
		b.transferDurationMs.Record(ctx, durationMs, metric.WithAttributes(attribute.String("status", status)))
	}
}

// RecordIdempotencyConflict increments duplicate idempotency rejection counter.
func (b *BusinessMetrics) RecordIdempotencyConflict(ctx context.Context) {
	if b == nil || b.idempotencyConflict == nil {
		return
	}
	b.idempotencyConflict.Add(ctx, 1)
}

// RecordSagaCompensation increments SAGA compensation counter (outcome: recovered | exhausted).
func (b *BusinessMetrics) RecordSagaCompensation(ctx context.Context, outcome string) {
	if b == nil || b.sagaCompensations == nil {
		return
	}
	b.sagaCompensations.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// RecordOutboxEvent increments outbox event relay counter (status: published | failed).
func (b *BusinessMetrics) RecordOutboxEvent(ctx context.Context, status string) {
	if b == nil || b.outboxEventsTotal == nil {
		return
	}
	b.outboxEventsTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("status", status)))
}

// RecordQRIntent increments dynamic QR lifecycle counter (action: created | consumed | rejected).
func (b *BusinessMetrics) RecordQRIntent(ctx context.Context, action string) {
	if b == nil || b.qrIntentsTotal == nil {
		return
	}
	b.qrIntentsTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("action", action)))
}

// RecordAuthLogin increments auth login counter (status: success | failed | totp_required).
func (b *BusinessMetrics) RecordAuthLogin(ctx context.Context, status string) {
	if b == nil || b.authLoginsTotal == nil {
		return
	}
	b.authLoginsTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("status", status)))
}

// RecordAuthLockout increments brute-force lockout counter.
func (b *BusinessMetrics) RecordAuthLockout(ctx context.Context) {
	if b == nil || b.authLockoutsTotal == nil {
		return
	}
	b.authLockoutsTotal.Add(ctx, 1)
}

// RecordNotification increments notification counter (channel: email | in_app, status: sent | failed | duplicate).
func (b *BusinessMetrics) RecordNotification(ctx context.Context, channel, status string) {
	if b == nil || b.notificationsTotal == nil {
		return
	}
	b.notificationsTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("channel", channel),
		attribute.String("status", status),
	))
}

// RecordWorkerPDF increments PDF generation counter (pdfType: statement | receipt, status: completed | failed).
func (b *BusinessMetrics) RecordWorkerPDF(ctx context.Context, pdfType, status string) {
	if b == nil || b.workerPDFsTotal == nil {
		return
	}
	b.workerPDFsTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("type", pdfType),
		attribute.String("status", status),
	))
}

// RecordWorkerDLQ increments Kafka DLQ routing counter.
func (b *BusinessMetrics) RecordWorkerDLQ(ctx context.Context) {
	if b == nil || b.workerDLQTotal == nil {
		return
	}
	b.workerDLQTotal.Add(ctx, 1)
}
