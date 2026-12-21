package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad_DefaultsAndOverrides(t *testing.T) {
	t.Setenv("PORT", "4005")
	t.Setenv("KAFKA_TOPIC_DLQ", "custom-dlq")
	t.Setenv("LOG_LEVEL", "debug")

	cfg := Load("1.2.3")
	assert.Equal(t, "4005", cfg.HTTPPort)
	assert.Equal(t, "custom-dlq", cfg.KafkaDLQTopic)
	assert.Equal(t, "1.2.3", cfg.ServiceVersion)
}
