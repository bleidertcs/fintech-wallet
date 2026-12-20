package telemetry

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitWithoutOTLPEndpoint(t *testing.T) {
	provider, err := Init(context.Background(), Config{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
		Environment:    "test",
		LogLevel:       slog.LevelInfo,
	})
	require.NoError(t, err)
	require.NotNil(t, provider)
	require.NotNil(t, provider.Logger)
	assert.NoError(t, provider.Shutdown(context.Background()))
}

func TestParseOTLPEndpoint(t *testing.T) {
	host, insecure, err := parseOTLPEndpoint("http://localhost:4318")
	require.NoError(t, err)
	assert.Equal(t, "localhost:4318", host)
	assert.True(t, insecure)

	host, insecure, err = parseOTLPEndpoint("https://otel.example.com:4318")
	require.NoError(t, err)
	assert.Equal(t, "otel.example.com:4318", host)
	assert.False(t, insecure)
}
