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

	httpadapter "github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/adapter/primary/http"
	kafkaadapter "github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/adapter/primary/kafka"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/adapter/secondary/grpcclient"
	pgrepo "github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/adapter/secondary/postgres"
	smtpadapter "github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/adapter/secondary/smtp"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/config"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/service"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/grpcx"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/health"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/postgres"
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
		slog.Error("notification-service terminated with error", "error", err)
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
		return fmt.Errorf("connecting to notificationdb: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("getting sql.DB handle: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	grpcConn, err := grpcx.NewClientConn(cfg.UserServiceGRPCAddr)
	if err != nil {
		return fmt.Errorf("dialing user-service gRPC: %w", err)
	}
	defer func() { _ = grpcConn.Close() }()

	// Manual constructor DI
	repo := pgrepo.NewNotificationRepository(db)
	mailer := smtpadapter.NewMailer(cfg.MailHost, cfg.MailPort, cfg.MailFrom)
	profileClient := grpcclient.NewUserProfileClient(userv1.NewUserServiceClient(grpcConn))
	svc := service.NewNotificationService(repo, mailer, profileClient, tel.Logger)

	httpHandler := httpadapter.NewHandler(svc)
	healthHandler := health.NewHandler(cfg.ServiceName, cfg.ServiceVersion, func(pingCtx context.Context) error {
		return sqlDB.PingContext(pingCtx)
	})

	consumer, err := kafkaadapter.NewConsumer(cfg.KafkaBrokers, cfg.KafkaGroupID, cfg.KafkaTransferTopic, svc, tel.Logger)
	if err != nil {
		tel.Logger.Warn("kafka consumer initialization failed", "error", err)
	}

	router := chi.NewRouter()
	router.Use(middleware.Recoverer)
	router.Use(httpx.CorrelationIDMiddleware)
	router.Use(httpx.SecurityHeadersMiddleware)
	router.Use(httpx.CORSMiddleware(nil))
	router.Use(httpx.RequestLogger(tel.Logger))
	healthHandler.RegisterRoutes(router)
	httpHandler.RegisterRoutes(router)
	httpx.RegisterSwaggerRoutes(router, "/notifications", "Notification Service API (Go)", cfg.ServiceVersion, map[string]any{
		"/notifications/health":              map[string]any{"get": map[string]any{"summary": "Healthcheck"}},
		"/notifications/user/{userId}":       map[string]any{"get": map[string]any{"summary": "List notifications for user"}},
		"/notifications/{id}/read":           map[string]any{"patch": map[string]any{"summary": "Mark notification as read"}, "put": map[string]any{"summary": "Mark notification as read (alias)"}},
		"/notifications/unread-count/{id}":   map[string]any{"get": map[string]any{"summary": "Unread notifications count"}},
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

	if consumer != nil {
		g.Go(func() error {
			consumer.Run(gCtx)
			return nil
		})
	}

	g.Go(func() error {
		tel.Logger.Info("notification-service HTTP server listening", "port", cfg.HTTPPort)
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
