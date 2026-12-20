package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config holds 12-Factor environment configuration for transaction-service.
type Config struct {
	HTTPPort            string
	DatabaseURL         string
	MaxOpenConns        int
	RedisHost           string
	RedisPort           string
	RedisPassword       string
	UserServiceGRPCAddr string
	KafkaBrokers        []string
	KafkaTransferTopic  string
	Environment         string
	ServiceName         string
	ServiceVersion      string
	OTLPEndpoint        string
	LogLevel            slog.Level
}

// Load reads environment variables with safe local defaults.
func Load(defaultVersion string) Config {
	maxConns := 20
	if raw := strings.TrimSpace(os.Getenv("DB_MAX_OPEN_CONNS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			maxConns = n
		}
	}

	version := getEnv("OTEL_SERVICE_VERSION", getEnv("APP_VERSION", defaultVersion))
	if version == "" {
		version = "1.1.1"
	}

	brokers := make([]string, 0)
	for _, b := range strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ",") {
		if trimmed := strings.TrimSpace(b); trimmed != "" {
			brokers = append(brokers, trimmed)
		}
	}

	return Config{
		HTTPPort:            getEnv("PORT", "3003"),
		DatabaseURL:         getEnv("DATABASE_URL", "postgresql://postgres:12345@localhost:6432/transactiondb?schema=public&sslmode=disable"),
		MaxOpenConns:        maxConns,
		RedisHost:           getEnv("REDIS_HOST", "localhost"),
		RedisPort:           getEnv("REDIS_PORT", "6379"),
		RedisPassword:       os.Getenv("REDIS_PASSWORD"),
		UserServiceGRPCAddr: getEnv("USER_SERVICE_GRPC_ADDR", "localhost:50051"),
		KafkaBrokers:        brokers,
		KafkaTransferTopic:  getEnv("KAFKA_TOPIC_TRANSFER_COMPLETED", "transfer_completed"),
		Environment:         getEnv("APP_ENV", "development"),
		ServiceName:         getEnv("OTEL_SERVICE_NAME", "transaction-service"),
		ServiceVersion:      version,
		OTLPEndpoint:        strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		LogLevel:            parseLogLevel(getEnv("LOG_LEVEL", "info")),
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
