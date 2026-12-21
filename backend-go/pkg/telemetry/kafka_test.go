package telemetry

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestKafkaProducerAndConsumerSpans(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(context.Background())
	})

	// Producer span + W3C propagation header.
	pCtx, pSpan, carrier := StartKafkaProducerSpan(context.Background(), "transaction-service", "transfer_completed", "transaction-service", 128)
	RecordKafkaPartition(pSpan, 2)
	EndKafkaSpan(pSpan, nil)
	assert.NotEmpty(t, carrier.Get("traceparent"))

	// Consumer span linked to producer trace.
	_, cSpan := StartKafkaConsumerSpan(context.Background(), "notification-service-consumer", "transfer_completed", "notification-group", "notification-service-consumer", 2, 128, carrier)
	EndKafkaSpan(cSpan, nil)

	spans := exporter.GetSpans()
	require.Len(t, spans, 2)

	prod := spans[0]
	cons := spans[1]
	assert.Equal(t, trace.SpanKindProducer, prod.SpanKind)
	assert.Equal(t, trace.SpanKindConsumer, cons.SpanKind)
	assert.Equal(t, trace.SpanContextFromContext(pCtx).TraceID(), cons.SpanContext.TraceID())

	prodAttrs := attrsToMap(prod.Attributes)
	assert.Equal(t, "kafka", prodAttrs["messaging.system"])
	assert.Equal(t, "transfer_completed", prodAttrs["messaging.destination.name"])
	assert.Equal(t, "2", prodAttrs["messaging.destination.partition.id"])

	consAttrs := attrsToMap(cons.Attributes)
	assert.Equal(t, "kafka", consAttrs["messaging.system"])
	assert.Equal(t, "transfer_completed", consAttrs["messaging.destination.name"])
	assert.Equal(t, "2", consAttrs["messaging.destination.partition.id"])
	assert.Equal(t, "notification-group", consAttrs["messaging.kafka.consumer.group"])
	assert.Equal(t, "notification-service-consumer", consAttrs["messaging.client_id"])
	assert.Equal(t, int64(128), consAttrs["messaging.message.body.size"])
}

func attrsToMap(attrs []attribute.KeyValue) map[string]any {
	m := make(map[string]any, len(attrs))
	for _, a := range attrs {
		m[string(a.Key)] = a.Value.AsInterface()
	}
	return m
}

func TestRecordKafkaConsumerFetchLatency(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	prevMP := otel.GetMeterProvider()
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		otel.SetMeterProvider(prevMP)
		_ = mp.Shutdown(context.Background())
	})

	RecordKafkaConsumerFetchLatency(context.Background(), "worker-service", 12.5)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	found := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "kafka.consumer.fetch_latency_avg" {
				found = true
				assert.Equal(t, "ms", m.Unit)
			}
		}
	}
	assert.True(t, found, "expected kafka.consumer.fetch_latency_avg metric to be recorded")
}
