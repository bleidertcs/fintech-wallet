package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/grpcx"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/health"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/postgres"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/telemetry"
	grpcadapter "github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/adapter/primary/grpc"
	httpadapter "github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/adapter/primary/http"
	pgrepo "github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/adapter/secondary/postgres"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/config"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	grpchealth "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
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
		slog.Error("user-service terminated with error", "error", err)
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

	db, err := postgres.NewGormDB(ctx, cfg.DatabaseURL,
		postgres.WithMaxOpenConns(cfg.MaxOpenConns),
	)
	if err != nil {
		return fmt.Errorf("connecting to userdb: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("getting sql.DB handle: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	// Manual constructor DI (composition root)
	repo := pgrepo.NewUserRepository(db)
	userSvc := service.NewUserService(repo)
	httpHandler := httpadapter.NewHandler(userSvc)
	grpcHandler := grpcadapter.NewServer(userSvc)
	healthHandler := health.NewHandler(cfg.ServiceName, cfg.ServiceVersion, func(pingCtx context.Context) error {
		return sqlDB.PingContext(pingCtx)
	})

	// HTTP Router
	router := chi.NewRouter()
	router.Use(middleware.Recoverer)
	router.Use(httpx.CorrelationIDMiddleware)
	router.Use(httpx.SecurityHeadersMiddleware)
	router.Use(httpx.CORSMiddleware(nil))
	router.Use(httpx.RequestLogger(tel.Logger))
	healthHandler.RegisterRoutes(router)
	httpHandler.RegisterRoutes(router)
	httpx.RegisterSwaggerRoutes(router, "/users", "User Service API (Go)", cfg.ServiceVersion, map[string]any{
		"/users/health":                   map[string]any{"get": map[string]any{"summary": "Healthcheck"}},
		"/users":                          map[string]any{"get": map[string]any{"summary": "List profiles"}, "post": map[string]any{"summary": "Create profile"}},
		"/users/profile/{id}":             map[string]any{"get": map[string]any{"summary": "Get profile by ID"}},
		"/users/profile/by-email/{email}": map[string]any{"get": map[string]any{"summary": "Get profile by email"}},
		"/users/profile/{id}/balance":     map[string]any{"put": map[string]any{"summary": "Update balance atomically"}},
		"/users/profile/{id}/settings":    map[string]any{"put": map[string]any{"summary": "Update daily limit & currency"}},
	})

	httpServer := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           otelhttp.NewHandler(router, cfg.ServiceName),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// gRPC Server
	grpcLis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		return fmt.Errorf("listening on grpc port %s: %w", cfg.GRPCPort, err)
	}
	grpcServer := grpc.NewServer(grpcx.NewServerOptions(tel.Logger)...)
	userv1.RegisterUserServiceServer(grpcServer, grpcHandler)
	grpcHealthSrv := grpchealth.NewServer()
	grpcHealthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, grpcHealthSrv)

	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		tel.Logger.Info("user-service HTTP server listening", "port", cfg.HTTPPort)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server error: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		tel.Logger.Info("user-service gRPC server listening", "port", cfg.GRPCPort)
		if err := grpcServer.Serve(grpcLis); err != nil {
			return fmt.Errorf("grpc server error: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-gCtx.Done()
		tel.Logger.Info("shutting down user-service servers")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		grpcDone := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(grpcDone)
		}()
		select {
		case <-grpcDone:
		case <-shutdownCtx.Done():
			grpcServer.Stop()
		}

		return httpServer.Shutdown(shutdownCtx)
	})

	return g.Wait()
}
