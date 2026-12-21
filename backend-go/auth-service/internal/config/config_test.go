package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad_DefaultsAndOverrides(t *testing.T) {
	t.Setenv("PORT", "4001")
	t.Setenv("DB_MAX_OPEN_CONNS", "24")
	t.Setenv("LOG_LEVEL", "warn")

	cfg := Load("1.2.3")
	assert.Equal(t, "4001", cfg.HTTPPort)
	assert.Equal(t, 24, cfg.MaxOpenConns)
	assert.Equal(t, "1.2.3", cfg.ServiceVersion)
}
