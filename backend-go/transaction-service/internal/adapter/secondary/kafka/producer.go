package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/twmb/franz-go/pkg/kgo"
)

const producerClientID = "transaction-service"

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
		kgo.ClientID(producerClientID),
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

	spanCtx, span, carrier := telemetry.StartKafkaProducerSpan(pubCtx, producerClientID, topic, producerClientID, len(payload))
	headers := make([]kgo.RecordHeader, 0, len(carrier))
	for k, v := range carrier {
		headers = append(headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
	}

	rec := &kgo.Record{
		Topic:   topic,
		Key:     []byte(key),
		Value:   payload,
		Headers: headers,
	}
	res := p.client.ProduceSync(spanCtx, rec)
	err := res.FirstErr()
	if err == nil && len(res) > 0 && res[0].Record != nil {
		telemetry.RecordKafkaPartition(span, res[0].Record.Partition)
	}
	telemetry.EndKafkaSpan(span, err)
	if err != nil {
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
