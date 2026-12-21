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

	httpadapter "github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/primary/http"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/grpcclient"
	kafkaadapter "github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/kafka"
	pgrepo "github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/postgres"
	redisadapter "github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/redis"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/security"
	smtpadapter "github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/adapter/secondary/smtp"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/config"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/service"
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
)

var version = "1.2.0"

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
		slog.Error("auth-service terminated with error", "error", err)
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
		return fmt.Errorf("connecting to authdb: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("getting sql.DB handle: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	redisClient, err := redisx.NewClient(ctx, redisx.Config{
		Host:     cfg.RedisHost,
		Port:     cfg.RedisPort,
		Password: cfg.RedisPassword,
	})
	if err != nil {
		tel.Logger.Warn("redis unavailable at startup, continuing with fallback", "error", err)
	}
	if redisClient != nil {
		defer func() { _ = redisClient.Close() }()
	}

	grpcConn, err := grpcx.NewClientConn(cfg.UserServiceGRPCAddr)
	if err != nil {
		return fmt.Errorf("dialing user-service gRPC: %w", err)
	}
	defer func() { _ = grpcConn.Close() }()

	alertProducer, err := kafkaadapter.NewSecurityAlertProducer(cfg.KafkaBrokers, cfg.SecurityAlertTopic, tel.Logger)
	if err != nil {
		tel.Logger.Warn("kafka security alert producer unavailable", "error", err)
	} else {
		defer alertProducer.Close()
	}

	jwtSvc, err := security.NewJWTService(cfg.JWTSecret, cfg.JWTExpiration, cfg.JWTRefreshTTL)
	if err != nil {
		return fmt.Errorf("initializing jwt service: %w", err)
	}

	// Manual constructor DI
	userRepo := pgrepo.NewUserRepository(db)
	cacheAdapter := redisadapter.NewCacheAdapter(redisClient, tel.Logger)
	mailer := smtpadapter.NewMailer(cfg.MailHost, cfg.MailPort, cfg.MailFrom, cfg.FrontendURL)
	profileClient := grpcclient.NewUserProfileClient(userv1.NewUserServiceClient(grpcConn))
	totpSvc := security.NewTOTPService()

	authSvc := service.NewAuthService(userRepo, jwtSvc, cacheAdapter, mailer, profileClient, alertProducer, totpSvc, tel.Logger)
	httpHandler := httpadapter.NewHandler(authSvc, jwtSvc, cacheAdapter, cfg.FrontendURL)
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
	httpx.RegisterSwaggerRoutes(router, "/auth", "Auth Service API (Go)", cfg.ServiceVersion, map[string]any{
		"/auth/health":              map[string]any{"get": map[string]any{"summary": "Healthcheck"}},
		"/auth/register":            map[string]any{"post": map[string]any{"summary": "Register user"}},
		"/auth/login":               map[string]any{"post": map[string]any{"summary": "Login with email & password"}},
		"/auth/verify-totp":         map[string]any{"post": map[string]any{"summary": "Complete 2FA TOTP login"}},
		"/auth/refresh":             map[string]any{"post": map[string]any{"summary": "Rotate refresh token"}},
		"/auth/logout":              map[string]any{"post": map[string]any{"summary": "Logout & revoke token"}},
		"/auth/sessions":            map[string]any{"get": map[string]any{"summary": "List active sessions"}},
		"/auth/sessions/{id}":       map[string]any{"delete": map[string]any{"summary": "Revoke session"}},
		"/auth/verify-email":        map[string]any{"get": map[string]any{"summary": "Verify email token"}},
		"/auth/resend-verification": map[string]any{"post": map[string]any{"summary": "Resend verification email"}},
		"/auth/setup-totp":          map[string]any{"post": map[string]any{"summary": "Setup 2FA TOTP secret & QR"}},
		"/auth/enable-totp":         map[string]any{"post": map[string]any{"summary": "Enable 2FA TOTP"}},
		"/auth/disable-totp":        map[string]any{"post": map[string]any{"summary": "Disable 2FA TOTP"}},
		"/auth/change-password":     map[string]any{"put": map[string]any{"summary": "Change password"}},
		"/auth/promote-admin":       map[string]any{"put": map[string]any{"summary": "Promote user to ADMIN"}},
	})

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           otelhttp.NewHandler(router, cfg.ServiceName),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		tel.Logger.Info("auth-service HTTP server listening", "port", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		tel.Logger.Info("shutting down auth-service")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
