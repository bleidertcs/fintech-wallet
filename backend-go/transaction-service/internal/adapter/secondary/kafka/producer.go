package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Producer implements port.EventPublisher using franz-go.
type Producer struct {
	client *kgo.Client
}

// NewProducer creates a franz-go Kafka producer client.
func NewProducer(brokers []string) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one Kafka broker is required")
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID("transaction-service"),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}
	return &Producer{client: client}, nil
}

// Publish writes a single record synchronously to Kafka.
func (p *Producer) Publish(ctx context.Context, topic, key string, payload []byte) error {
	pubCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rec := &kgo.Record{
		Topic: topic,
		Key:   []byte(key),
		Value: payload,
	}
	if err := p.client.ProduceSync(pubCtx, rec).FirstErr(); err != nil {
		return fmt.Errorf("produce kafka record to %s: %w", topic, err)
	}
	return nil
}

// Close flushes and closes the underlying Kafka client.
func (p *Producer) Close() {
	if p.client != nil {
		p.client.Close()
	}
}
