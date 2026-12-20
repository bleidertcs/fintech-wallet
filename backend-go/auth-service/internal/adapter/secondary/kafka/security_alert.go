package kafkaadapter

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

var _ port.SecurityAlertPublisher = (*SecurityAlertProducer)(nil)

type alertEnvelope struct {
	EventID    string                    `json:"eventId"`
	EventType  string                    `json:"eventType"`
	Version    int                       `json:"version"`
	OccurredAt string                    `json:"occurredAt"`
	Producer   string                    `json:"producer"`
	Data       domain.SecurityAlertEvent `json:"data"`
}

// SecurityAlertProducer publishes brute-force and token-reuse alerts to Kafka via franz-go.
type SecurityAlertProducer struct {
	client *kgo.Client
	topic  string
	logger *slog.Logger
}

// NewSecurityAlertProducer creates a non-blocking Kafka producer for auth_security_alert.
func NewSecurityAlertProducer(brokers []string, topic string, logger *slog.Logger) (*SecurityAlertProducer, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if topic == "" {
		topic = "auth_security_alert"
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID("auth-service-security-producer"),
		kgo.AllowAutoTopicCreation(),
		kgo.ProduceRequestTimeout(3*time.Second),
	)
	if err != nil {
		return nil, err
	}
	return &SecurityAlertProducer{
		client: client,
		topic:  topic,
		logger: logger,
	}, nil
}

func (p *SecurityAlertProducer) PublishSecurityAlert(ctx context.Context, event domain.SecurityAlertEvent) error {
	env := alertEnvelope{
		EventID:    uuid.NewString(),
		EventType:  event.Type,
		Version:    1,
		OccurredAt: event.OccurredAt,
		Producer:   "auth-service",
		Data:       event,
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}

	produceCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	res := p.client.ProduceSync(produceCtx, &kgo.Record{
		Topic: p.topic,
		Key:   []byte(event.Email),
		Value: raw,
	})
	if err := res.FirstErr(); err != nil {
		p.logger.WarnContext(ctx, "failed to publish auth security alert to kafka", "type", event.Type, "error", err)
		return nil
	}
	return nil
}

// Close flushes and closes the underlying Kafka client.
func (p *SecurityAlertProducer) Close() {
	if p.client != nil {
		p.client.Close()
	}
}
