package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad_DefaultsAndOverrides(t *testing.T) {
	t.Setenv("PORT", "4002")
	t.Setenv("GRPC_PORT", "50061")
	t.Setenv("LOG_LEVEL", "debug")

	cfg := Load("1.2.3")
	assert.Equal(t, "4002", cfg.HTTPPort)
	assert.Equal(t, "50061", cfg.GRPCPort)
	assert.Equal(t, "1.2.3", cfg.ServiceVersion)
}
