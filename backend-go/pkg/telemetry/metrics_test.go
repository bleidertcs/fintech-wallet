package telemetry

import (
	"context"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBusinessMetrics_RecordAndCollect(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })

	bm, err := NewBusinessMetrics(mp)
	require.NoError(t, err)

	ctx := context.Background()
	bm.RecordTransfer(ctx, "success", "VES", 150.5, 42.3)
	bm.RecordIdempotencyConflict(ctx)
	bm.RecordSagaCompensation(ctx, "recovered")
	bm.RecordOutboxEvent(ctx, "published")
	bm.RecordQRIntent(ctx, "created")
	bm.RecordAuthLogin(ctx, "success")
	bm.RecordAuthLockout(ctx)
	bm.RecordNotification(ctx, "email", "sent")
	bm.RecordWorkerPDF(ctx, "statement", "completed")
	bm.RecordWorkerDLQ(ctx)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(ctx, &rm))

	names := make(map[string]bool)
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			names[m.Name] = true
		}
	}

	expected := []string{
		"fintech_transfers_total",
		"fintech_transfer_amount_total",
		"fintech_transfer_duration_ms",
		"fintech_idempotency_conflicts_total",
		"fintech_saga_compensations_total",
		"fintech_outbox_events_total",
		"fintech_qr_intents_total",
		"fintech_auth_logins_total",
		"fintech_auth_lockouts_total",
		"fintech_notifications_total",
		"fintech_worker_pdfs_total",
		"fintech_worker_dlq_total",
	}
	for _, name := range expected {
		assert.True(t, names[name], "missing metric %s", name)
	}
}
