package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpadapter "github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/adapter/primary/http"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/adapter/secondary/grpcclient"
	kafkaadapter "github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/adapter/secondary/kafka"
	pgrepo "github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/adapter/secondary/postgres"
	redisadapter "github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/adapter/secondary/redis"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/config"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/service"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/grpcx"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/health"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/postgres"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/redisx"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/sync/errgroup"
)

var version = "1.1.1"

func main() {
	healthCheck := flag.Bool("healthcheck", false, "run local HTTP liveness probe and exit")
	flag.Parse()

	cfg := config.Load(version)
	if *healthCheck {
		if err := health.RunProbe(cfg.HTTPPort); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if err := run(cfg); err != nil {
		slog.Error("transaction-service terminated with error", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	tel, err := telemetry.Init(ctx, telemetry.Config{
		ServiceName:    cfg.ServiceName,
		ServiceVersion: cfg.ServiceVersion,
		Environment:    cfg.Environment,
		OTLPEndpoint:   cfg.OTLPEndpoint,
		LogLevel:       cfg.LogLevel,
	})
	if err != nil {
		return fmt.Errorf("initializing telemetry: %w", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tel.Shutdown(shutdownCtx)
	}()

	db, err := postgres.NewGormDB(ctx, cfg.DatabaseURL, postgres.WithMaxOpenConns(cfg.MaxOpenConns))
	if err != nil {
		return fmt.Errorf("connecting to transactiondb: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("getting sql.DB handle: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	rdb, err := redisx.NewClient(ctx, redisx.Config{
		Host:     cfg.RedisHost,
		Port:     cfg.RedisPort,
		Password: cfg.RedisPassword,
	})
	if err != nil {
		tel.Logger.Warn("redis unavailable at startup; using fallback paths", "error", err)
	}
	if rdb != nil {
		defer func() { _ = rdb.Close() }()
	}

	grpcConn, err := grpcx.NewClientConn(cfg.UserServiceGRPCAddr)
	if err != nil {
		return fmt.Errorf("dialing user-service gRPC: %w", err)
	}
	defer func() { _ = grpcConn.Close() }()

	var publisher *kafkaadapter.Producer
	publisher, err = kafkaadapter.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		tel.Logger.Warn("kafka producer initialization failed; outbox will retry", "error", err)
	} else {
		defer publisher.Close()
	}

	// Manual constructor DI
	repo := pgrepo.NewTransactionRepository(db)
	userClient := grpcclient.NewUserClient(userv1.NewUserServiceClient(grpcConn))
	idemStore := redisadapter.NewIdempotencyStore(rdb)
	qrStore := redisadapter.NewQRIntentStore(rdb)
	relay := service.NewOutboxRelay(repo, publisher, cfg.KafkaTransferTopic, tel.Logger)
	svc := service.NewTransactionService(repo, userClient, idemStore, qrStore, relay, tel.Logger)

	httpHandler := httpadapter.NewHandler(svc)
	healthHandler := health.NewHandler(cfg.ServiceName, cfg.ServiceVersion, func(pingCtx context.Context) error {
		return sqlDB.PingContext(pingCtx)
	})

	router := chi.NewRouter()
	router.Use(middleware.Recoverer)
	router.Use(httpx.CorrelationIDMiddleware)
	router.Use(httpx.SecurityHeadersMiddleware)
	router.Use(httpx.CORSMiddleware(nil))
	router.Use(httpx.RequestLogger(tel.Logger))
	healthHandler.RegisterRoutes(router)
	httpHandler.RegisterRoutes(router)
	httpx.RegisterSwaggerRoutes(router, "/transactions", "Transaction Service API (Go)", cfg.ServiceVersion, map[string]any{
		"/transactions/health":             map[string]any{"get": map[string]any{"summary": "Healthcheck"}},
		"/transactions/transfer":           map[string]any{"post": map[string]any{"summary": "Execute idempotent transfer (CQRS + SAGA)"}},
		"/transactions/all":                map[string]any{"get": map[string]any{"summary": "List all transactions"}},
		"/transactions/user/{userId}":      map[string]any{"get": map[string]any{"summary": "List transactions for user"}},
		"/transactions/{id}":               map[string]any{"get": map[string]any{"summary": "Get transaction by ID"}},
		"/transactions/qr-intent":          map[string]any{"post": map[string]any{"summary": "Create single-use dynamic QR intent"}},
		"/transactions/qr-intent/{id}":     map[string]any{"get": map[string]any{"summary": "Get dynamic QR intent"}},
		"/transactions/request":            map[string]any{"post": map[string]any{"summary": "Create money request"}},
		"/transactions/requests/{userId}":  map[string]any{"get": map[string]any{"summary": "List money requests for user"}},
		"/transactions/requests/{id}/accept": map[string]any{"put": map[string]any{"summary": "Accept money request"}},
		"/transactions/requests/{id}/reject": map[string]any{"put": map[string]any{"summary": "Reject money request"}},
	})

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           otelhttp.NewHandler(router, cfg.ServiceName),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		relay.Run(gCtx)
		return nil
	})

	g.Go(func() error {
		tel.Logger.Info("transaction-service HTTP server listening", "port", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server error: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-gCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	})

	return g.Wait()
}
