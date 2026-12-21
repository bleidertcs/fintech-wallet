package telemetry

import (
	"context"
	"strconv"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

var (
	kafkaFetchLatencyMu    sync.RWMutex
	kafkaFetchLatencyMP    metric.MeterProvider
	kafkaFetchLatencyGauge metric.Float64Gauge
)

// RecordKafkaConsumerFetchLatency records the measured PollFetches duration (in milliseconds)
// to the OpenTelemetry gauge kafka.consumer.fetch_latency_avg expected by SigNoz Messaging Queues.
func RecordKafkaConsumerFetchLatency(ctx context.Context, clientID string, latencyMs float64) {
	if latencyMs < 0 {
		return
	}
	mp := otel.GetMeterProvider()
	if mp == nil {
		return
	}

	kafkaFetchLatencyMu.RLock()
	g := kafkaFetchLatencyGauge
	same := kafkaFetchLatencyMP == mp
	kafkaFetchLatencyMu.RUnlock()

	if !same || g == nil {
		created, err := mp.Meter(meterName).Float64Gauge(
			"kafka.consumer.fetch_latency_avg",
			metric.WithUnit("ms"),
			metric.WithDescription("Average time taken for a Kafka consumer fetch request"),
		)
		if err != nil {
			return
		}
		kafkaFetchLatencyMu.Lock()
		kafkaFetchLatencyMP = mp
		kafkaFetchLatencyGauge = created
		g = created
		kafkaFetchLatencyMu.Unlock()
	}

	g.Record(ctx, latencyMs, metric.WithAttributes(
		attribute.String("messaging.client_id", clientID),
		attribute.String("client.id", clientID),
		attribute.String("messaging.system", "kafka"),
	))
}

// StartKafkaProducerSpan starts an OpenTelemetry PRODUCER span following SigNoz Messaging Queues
// semantic conventions and returns a MapCarrier containing W3C traceparent/tracestate headers to
// attach to the outbound Kafka record.
func StartKafkaProducerSpan(
	ctx context.Context,
	tracerName, topic, clientID string,
	payloadSize int,
) (context.Context, trace.Span, propagation.MapCarrier) {
	spanName := topic + " publish"
	ctx, span := otel.Tracer(tracerName).Start(
		ctx,
		spanName,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.operation", "publish"),
			attribute.String("messaging.destination.name", topic),
			attribute.String("messaging.client_id", clientID),
			attribute.Int("messaging.message.body.size", payloadSize),
		),
	)

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	return ctx, span, carrier
}

// StartKafkaConsumerSpan extracts W3C trace context from inbound Kafka headers (if present) and
// starts an OpenTelemetry CONSUMER span following SigNoz Messaging Queues semantic conventions.
func StartKafkaConsumerSpan(
	ctx context.Context,
	tracerName, topic, groupID, clientID string,
	partition int32,
	payloadSize int,
	headers propagation.MapCarrier,
) (context.Context, trace.Span) {
	if len(headers) > 0 {
		ctx = otel.GetTextMapPropagator().Extract(ctx, headers)
	}
	spanName := topic + " process"
	return otel.Tracer(tracerName).Start(
		ctx,
		spanName,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.operation", "process"),
			attribute.String("messaging.destination.name", topic),
			attribute.String("messaging.destination.partition.id", strconv.Itoa(int(partition))),
			attribute.String("messaging.kafka.consumer.group", groupID),
			attribute.String("messaging.client_id", clientID),
			attribute.Int("messaging.message.body.size", payloadSize),
		),
	)
}

// RecordKafkaPartition sets the Kafka partition ID attribute on a span.
func RecordKafkaPartition(span trace.Span, partition int32) {
	if span == nil {
		return
	}
	span.SetAttributes(attribute.String("messaging.destination.partition.id", strconv.Itoa(int(partition))))
}

// EndKafkaSpan marks an error (if non-nil) and ends the span.
func EndKafkaSpan(span trace.Span, err error) {
	if span == nil {
		return
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	} else {
		span.SetStatus(codes.Ok, "")
	}
	span.End()
}
