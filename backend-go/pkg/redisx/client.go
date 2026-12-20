package redisx

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// Config holds Redis client connection settings.
type Config struct {
	Host     string
	Port     string
	Password string
	DB       int
}

// NewClient creates a go-redis/v9 client with OpenTelemetry tracing enabled
// and verifies connectivity with a bounded timeout.
func NewClient(ctx context.Context, cfg Config) (*redis.Client, error) {
	host := cfg.Host
	if host == "" {
		host = "localhost"
	}
	port := cfg.Port
	if port == "" {
		port = "6379"
	}

	client := redis.NewClient(&redis.Options{
		Addr:         fmt.Sprintf("%s:%s", host, port),
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		PoolSize:     20,
	})

	if err := redisotel.InstrumentTracing(client); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("instrumenting redis tracing: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if err := client.Ping(pingCtx).Err(); err != nil {
		// Return client even if Redis is temporarily unavailable so services can use fallback paths,
		// while surfacing the ping error to the caller for structured warning logs.
		return client, fmt.Errorf("pinging redis %s:%s: %w", host, port, err)
	}

	return client, nil
}
