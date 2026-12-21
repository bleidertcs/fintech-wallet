package kafkaadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/shopspring/decimal"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/propagation"
)

const notificationConsumerClientID = "notification-service-consumer"

type dualTransferEnvelope struct {
	EventID  string          `json:"eventId"`
	FromUser json.RawMessage `json:"fromUser"`
	ToUser   json.RawMessage `json:"toUser"`
	Amount   json.RawMessage `json:"amount"`
	Data     *struct {
		FromUser json.RawMessage `json:"fromUser"`
		ToUser   json.RawMessage `json:"toUser"`
		Amount   json.RawMessage `json:"amount"`
	} `json:"data"`
}

// Consumer consumes transfer_completed events via franz-go with bounded dedup and exponential backoff.
type Consumer struct {
	client  *kgo.Client
	groupID string
	svc     port.NotificationService
	logger  *slog.Logger

	mu        sync.Mutex
	seen      map[string]struct{}
	seenOrder []string
	maxSeen   int
}

// NewConsumer constructs a franz-go consumer for notification-service.
func NewConsumer(brokers []string, groupID, topic string, svc port.NotificationService, logger *slog.Logger) (*Consumer, error) {
	if logger == nil {
		logger = slog.Default()
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID(notificationConsumerClientID),
		kgo.ConsumerGroup(groupID),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		return nil, err
	}
	return &Consumer{
		client:  client,
		groupID: groupID,
		svc:     svc,
		logger:  logger,
		seen:    make(map[string]struct{}, 2000),
		maxSeen: 2000,
	}, nil
}

// Run polls Kafka records until ctx is canceled.
func (c *Consumer) Run(ctx context.Context) {
	defer c.client.Close()
	c.logger.InfoContext(ctx, "notification kafka consumer started")

	for {
		fetchStart := time.Now()
		fetches := c.client.PollFetches(ctx)
		if ctx.Err() != nil {
			c.logger.Info("notification kafka consumer stopping")
			return
		}
		fetchLatencyMs := float64(time.Since(fetchStart).Microseconds()) / 1000.0
		if errs := fetches.Errors(); len(errs) > 0 {
			for _, fe := range errs {
				c.logger.WarnContext(ctx, "kafka fetch error", "topic", fe.Topic, "error", fe.Err)
			}
		} else {
			telemetry.RecordKafkaConsumerFetchLatency(ctx, notificationConsumerClientID, fetchLatencyMs)
		}

		fetches.EachRecord(func(rec *kgo.Record) {
			if len(rec.Value) == 0 {
				return
			}
			carrier := propagation.MapCarrier{}
			for _, h := range rec.Headers {
				carrier[h.Key] = string(h.Value)
			}
			spanCtx, span := telemetry.StartKafkaConsumerSpan(
				ctx,
				notificationConsumerClientID,
				rec.Topic,
				c.groupID,
				notificationConsumerClientID,
				rec.Partition,
				len(rec.Value),
				carrier,
			)
			var handleErr error
			defer func() {
				telemetry.EndKafkaSpan(span, handleErr)
			}()

			eventID, event, err := ParseTransferEvent(rec.Value, fmt.Sprintf("%s-%d-%d", rec.Topic, rec.Partition, rec.Offset))
			if err != nil {
				handleErr = err
				c.logger.ErrorContext(spanCtx, "invalid transfer_completed payload", "error", err)
				return
			}
			if c.isDuplicate(eventID) {
				c.logger.WarnContext(spanCtx, "duplicate transfer event ignored", "event_id", eventID)
				return
			}

			if err := c.processWithRetry(spanCtx, event, 3); err != nil {
				handleErr = err
				c.logger.ErrorContext(spanCtx, "failed to process transfer notification after retries", "event_id", eventID, "error", err)
				return
			}
			c.markSeen(eventID)
		})
	}
}

// ParseTransferEvent supports both envelope.data.* and root-level fields for Strangler Fig compatibility.
func ParseTransferEvent(raw []byte, fallbackID string) (string, domain.TransferCompletedEvent, error) {
	var env dualTransferEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", domain.TransferCompletedEvent{}, fmt.Errorf("unmarshaling transfer envelope: %w", err)
	}
	eventID := env.EventID
	if eventID == "" {
		eventID = fallbackID
	}

	fromRaw, toRaw, amountRaw := env.FromUser, env.ToUser, env.Amount
	if env.Data != nil {
		if len(env.Data.FromUser) > 0 {
			fromRaw = env.Data.FromUser
		}
		if len(env.Data.ToUser) > 0 {
			toRaw = env.Data.ToUser
		}
		if len(env.Data.Amount) > 0 {
			amountRaw = env.Data.Amount
		}
	}

	fromID, err := parseInt64(fromRaw)
	if err != nil {
		return "", domain.TransferCompletedEvent{}, fmt.Errorf("invalid fromUser: %w", err)
	}
	toID, err := parseInt64(toRaw)
	if err != nil {
		return "", domain.TransferCompletedEvent{}, fmt.Errorf("invalid toUser: %w", err)
	}
	amount, err := parseDecimal(amountRaw)
	if err != nil {
		return "", domain.TransferCompletedEvent{}, fmt.Errorf("invalid amount: %w", err)
	}

	return eventID, domain.TransferCompletedEvent{
		FromUser: fromID,
		ToUser:   toID,
		Amount:   amount,
	}, nil
}

func (c *Consumer) processWithRetry(ctx context.Context, event domain.TransferCompletedEvent, maxRetries int) error {
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err := c.svc.ProcessTransferNotification(ctx, event); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt == maxRetries {
			break
		}
		backoff := time.Duration(1<<uint(attempt)) * 500 * time.Millisecond
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
	}
	return lastErr
}

func (c *Consumer) isDuplicate(eventID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, exists := c.seen[eventID]
	return exists
}

func (c *Consumer) markSeen(eventID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.seen[eventID]; exists {
		return
	}
	c.seen[eventID] = struct{}{}
	c.seenOrder = append(c.seenOrder, eventID)
	if len(c.seenOrder) > c.maxSeen {
		oldest := c.seenOrder[0]
		c.seenOrder = c.seenOrder[1:]
		delete(c.seen, oldest)
	}
}

func parseInt64(raw json.RawMessage) (int64, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strconv.ParseInt(s, 10, 64)
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int64(f), nil
	}
	return 0, fmt.Errorf("cannot parse %s as int64", string(raw))
}

func parseDecimal(raw json.RawMessage) (decimal.Decimal, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return decimal.NewFromString(s)
	}
	return decimal.NewFromString(string(raw))
}
