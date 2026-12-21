package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/port"
	"github.com/shopspring/decimal"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/propagation"
)

const workerClientID = "worker-service"

// DLQPayload represents the envelope published to transfer-events-dlq.
type DLQPayload struct {
	OriginalTopic string `json:"originalTopic"`
	RawMessage    string `json:"rawMessage"`
	Error         string `json:"error"`
	Timestamp     string `json:"timestamp"`
}

// ParsedTransferEvent is the normalized transfer_completed event payload.
type ParsedTransferEvent struct {
	FromUserID *int64
	ToUserID   *int64
	Amount     decimal.Decimal
}

// ParseTransferEvent supports both root-level fields (legacy worker) and nested envelope.data.* (dual envelope).
func ParseTransferEvent(raw []byte) (ParsedTransferEvent, error) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return ParsedTransferEvent{}, fmt.Errorf("invalid transfer event JSON: %w", err)
	}

	source := root
	if nested, ok := root["data"].(map[string]any); ok {
		// Merge nested fields as fallback when root lacks them.
		merged := make(map[string]any, len(nested)+len(root))
		for k, v := range nested {
			merged[k] = v
		}
		for k, v := range root {
			if k != "data" {
				merged[k] = v
			}
		}
		source = merged
	}

	fromUser := extractInt64Ptr(source, "sourceUserId", "fromUser", "fromUserId", "senderId")
	toUser := extractInt64Ptr(source, "targetUserId", "toUser", "toUserId", "recipientId")
	amount := extractDecimal(source, "amount")

	return ParsedTransferEvent{
		FromUserID: fromUser,
		ToUserID:   toUser,
		Amount:     amount,
	}, nil
}

func extractInt64Ptr(m map[string]any, keys ...string) *int64 {
	for _, k := range keys {
		val, ok := m[k]
		if !ok || val == nil {
			continue
		}
		switch v := val.(type) {
		case float64:
			if v != 0 {
				n := int64(v)
				return &n
			}
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				continue
			}
			if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil && n != 0 {
				return &n
			}
		}
	}
	return nil
}

func extractDecimal(m map[string]any, key string) decimal.Decimal {
	val, ok := m[key]
	if !ok || val == nil {
		return decimal.Zero
	}
	switch v := val.(type) {
	case float64:
		return decimal.NewFromFloat(v)
	case string:
		if d, err := decimal.NewFromString(strings.TrimSpace(v)); err == nil {
			return d
		}
	case json.Number:
		if d, err := decimal.NewFromString(v.String()); err == nil {
			return d
		}
	}
	return decimal.Zero
}

// Consumer consumes transfer_completed events via franz-go and routes failures to DLQ.
type Consumer struct {
	client   *kgo.Client
	groupID  string
	topic    string
	dlqTopic string
	svc      port.WorkerService
	logger   *slog.Logger
}

// NewConsumer constructs a franz-go consumer/producer client for worker-service.
func NewConsumer(
	brokers []string,
	groupID, topic, dlqTopic string,
	svc port.WorkerService,
	logger *slog.Logger,
) (*Consumer, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one Kafka broker is required")
	}
	if dlqTopic == "" {
		dlqTopic = "transfer-events-dlq"
	}

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(groupID),
		kgo.ConsumeTopics(topic),
		kgo.ClientID(workerClientID),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}

	return &Consumer{
		client:   client,
		groupID:  groupID,
		topic:    topic,
		dlqTopic: dlqTopic,
		svc:      svc,
		logger:   logger,
	}, nil
}

// Run polls Kafka records until ctx is canceled.
func (c *Consumer) Run(ctx context.Context) {
	defer c.client.Close()
	c.logger.InfoContext(ctx, "worker kafka consumer started", "topic", c.topic, "dlqTopic", c.dlqTopic)

	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for {
		fetchStart := time.Now()
		fetches := c.client.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		fetchLatencyMs := float64(time.Since(fetchStart).Microseconds()) / 1000.0
		if errs := fetches.Errors(); len(errs) > 0 {
			for _, fe := range errs {
				c.logger.WarnContext(ctx, "kafka fetch error", "topic", fe.Topic, "partition", fe.Partition, "error", fe.Err)
			}
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			backoff = min(backoff*2, maxBackoff)
			continue
		}
		backoff = time.Second
		telemetry.RecordKafkaConsumerFetchLatency(ctx, workerClientID, fetchLatencyMs)

		fetches.EachRecord(func(rec *kgo.Record) {
			carrier := propagation.MapCarrier{}
			for _, h := range rec.Headers {
				carrier[h.Key] = string(h.Value)
			}
			spanCtx, span := telemetry.StartKafkaConsumerSpan(
				ctx,
				workerClientID,
				rec.Topic,
				c.groupID,
				workerClientID,
				rec.Partition,
				len(rec.Value),
				carrier,
			)
			err := c.handleRecord(spanCtx, rec.Topic, rec.Value)
			telemetry.EndKafkaSpan(span, err)
		})
	}
}

func (c *Consumer) handleRecord(ctx context.Context, topic string, value []byte) error {
	raw := string(value)
	event, err := ParseTransferEvent(value)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to parse transfer event", "topic", topic, "error", err)
		c.sendToDLQ(ctx, topic, raw, err.Error())
		return err
	}

	details := fmt.Sprintf("Procesado asíncronamente por Worker Service desde tópico %s", topic)
	if _, err := c.svc.RecordTransactionAudit(ctx, event.FromUserID, event.ToUserID, event.Amount, domain.EventTransferCompleted, details); err != nil {
		c.logger.ErrorContext(ctx, "failed to record audit log", "topic", topic, "error", err)
		c.sendToDLQ(ctx, topic, raw, err.Error())
		return err
	}
	return nil
}

func (c *Consumer) sendToDLQ(ctx context.Context, originalTopic, rawMessage, errMsg string) {
	payload := DLQPayload{
		OriginalTopic: originalTopic,
		RawMessage:    rawMessage,
		Error:         errMsg,
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to marshal DLQ payload", "error", err)
		return
	}

	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	spanCtx, span, carrier := telemetry.StartKafkaProducerSpan(pubCtx, workerClientID, c.dlqTopic, workerClientID, len(encoded))
	headers := make([]kgo.RecordHeader, 0, len(carrier))
	for k, v := range carrier {
		headers = append(headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
	}
	rec := &kgo.Record{
		Topic:   c.dlqTopic,
		Key:     []byte("error"),
		Value:   encoded,
		Headers: headers,
	}

	res := c.client.ProduceSync(spanCtx, rec)
	prodErr := res.FirstErr()
	if prodErr == nil && len(res) > 0 && res[0].Record != nil {
		telemetry.RecordKafkaPartition(span, res[0].Record.Partition)
	}
	telemetry.EndKafkaSpan(span, prodErr)
	if prodErr != nil {
		c.logger.ErrorContext(pubCtx, "failed to publish message to DLQ", "dlqTopic", c.dlqTopic, "error", prodErr)
		return
	}
	telemetry.Metrics().RecordWorkerDLQ(pubCtx)

	details := fmt.Sprintf("Mensaje no procesable enviado a DLQ %s: %s", c.dlqTopic, errMsg)
	if _, auditErr := c.svc.RecordTransactionAudit(pubCtx, nil, nil, decimal.Zero, domain.EventDLQTransferFailed, details); auditErr != nil {
		c.logger.ErrorContext(pubCtx, "failed to record DLQ audit log", "error", auditErr)
	}
}
