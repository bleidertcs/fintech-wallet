package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad_DefaultsAndOverrides(t *testing.T) {
	t.Setenv("PORT", "4003")
	t.Setenv("DB_MAX_OPEN_CONNS", "32")
	t.Setenv("KAFKA_BROKERS", "b1:9092, b2:9092")
	t.Setenv("LOG_LEVEL", "debug")

	cfg := Load("1.2.3")
	assert.Equal(t, "4003", cfg.HTTPPort)
	assert.Equal(t, 32, cfg.MaxOpenConns)
	assert.Equal(t, []string{"b1:9092", "b2:9092"}, cfg.KafkaBrokers)
	assert.Equal(t, "1.2.3", cfg.ServiceVersion)
}
