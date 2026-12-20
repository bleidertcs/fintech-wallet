package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config holds 12-Factor environment configuration for user-service.
type Config struct {
	HTTPPort       string
	GRPCPort       string
	DatabaseURL    string
	MaxOpenConns   int
	Environment    string
	ServiceName    string
	ServiceVersion string
	OTLPEndpoint   string
	LogLevel       slog.Level
}

// Load reads configuration from environment variables with safe local defaults.
func Load(defaultVersion string) Config {
	maxConns := 15
	if raw := strings.TrimSpace(os.Getenv("DB_MAX_OPEN_CONNS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			maxConns = n
		}
	}

	version := getEnv("OTEL_SERVICE_VERSION", getEnv("APP_VERSION", defaultVersion))
	if version == "" {
		version = "1.1.1"
	}

	return Config{
		HTTPPort:       getEnv("PORT", "3002"),
		GRPCPort:       getEnv("GRPC_PORT", "50051"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgresql://postgres:12345@localhost:6432/userdb?schema=public&pgbouncer=true&sslmode=disable"),
		MaxOpenConns:   maxConns,
		Environment:    getEnv("APP_ENV", "development"),
		ServiceName:    getEnv("OTEL_SERVICE_NAME", "user-service"),
		ServiceVersion: version,
		OTLPEndpoint:   strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		LogLevel:       parseLogLevel(getEnv("LOG_LEVEL", "info")),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
