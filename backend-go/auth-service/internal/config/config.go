package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds 12-Factor environment configuration for auth-service.
type Config struct {
	HTTPPort            string
	DatabaseURL         string
	MaxOpenConns        int
	JWTSecret           string
	JWTExpiration       time.Duration
	JWTRefreshTTL       time.Duration
	RedisHost           string
	RedisPort           string
	RedisPassword       string
	UserServiceGRPCAddr string
	KafkaBrokers        []string
	SecurityAlertTopic  string
	MailHost            string
	MailPort            string
	MailFrom            string
	FrontendURL         string
	Environment         string
	ServiceName         string
	ServiceVersion      string
	OTLPEndpoint        string
	LogLevel            slog.Level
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
		version = "1.2.0"
	}

	brokersRaw := getEnv("KAFKA_BROKERS", "localhost:9092")
	brokers := make([]string, 0)
	for _, b := range strings.Split(brokersRaw, ",") {
		if trimmed := strings.TrimSpace(b); trimmed != "" {
			brokers = append(brokers, trimmed)
		}
	}

	return Config{
		HTTPPort:            getEnv("PORT", "3001"),
		DatabaseURL:         getEnv("DATABASE_URL", "postgresql://postgres:12345@localhost:6432/authdb?schema=public&pgbouncer=true&sslmode=disable"),
		MaxOpenConns:        maxConns,
		JWTSecret:           getEnv("JWT_SECRET", "dGhpc2lzYXNlY3JldGtleWZvcmp3dHRva2VudmFsaWRhdGlvbmZpbnRlYch3YWxsZXQ="),
		JWTExpiration:       parseDuration(getEnv("JWT_EXPIRATION", "24h"), 24*time.Hour),
		JWTRefreshTTL:       parseDuration(getEnv("JWT_REFRESH_EXPIRATION", "168h"), 7*24*time.Hour),
		RedisHost:           getEnv("REDIS_HOST", "localhost"),
		RedisPort:           getEnv("REDIS_PORT", "6379"),
		RedisPassword:       os.Getenv("REDIS_PASSWORD"),
		UserServiceGRPCAddr: getEnv("USER_SERVICE_GRPC_ADDR", "localhost:50051"),
		KafkaBrokers:        brokers,
		SecurityAlertTopic:  getEnv("KAFKA_TOPIC_AUTH_SECURITY_ALERT", "auth_security_alert"),
		MailHost:            getEnv("MAIL_HOST", "localhost"),
		MailPort:            getEnv("MAIL_PORT", "1025"),
		MailFrom:            getEnv("MAIL_FROM", "noreply@fintechwallet.com"),
		FrontendURL:         strings.TrimRight(getEnv("APP_FRONTEND_URL", "http://localhost"), "/"),
		Environment:         getEnv("APP_ENV", "development"),
		ServiceName:         getEnv("OTEL_SERVICE_NAME", "auth-service"),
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

func parseDuration(raw string, fallback time.Duration) time.Duration {
	if raw == "" {
		return fallback
	}
	if strings.HasSuffix(raw, "d") {
		if days, err := strconv.Atoi(strings.TrimSuffix(raw, "d")); err == nil && days > 0 {
			return time.Duration(days) * 24 * time.Hour
		}
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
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
