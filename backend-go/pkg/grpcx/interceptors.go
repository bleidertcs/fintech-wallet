package grpcx

import (
	"context"
	"log/slog"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const correlationMetadataKey = "x-correlation-id"

// UnaryCorrelationClientInterceptor propagates X-Correlation-Id from context into outgoing gRPC metadata.
func UnaryCorrelationClientInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if cid := httpx.CorrelationIDFromContext(ctx); cid != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, correlationMetadataKey, cid)
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// UnaryLoggingInterceptor logs gRPC unary RPC method, duration, and status code.
func UnaryLoggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		code := status.Code(err)

		attrs := []any{
			"grpc.method", info.FullMethod,
			"grpc.code", code.String(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if vals := md.Get(correlationMetadataKey); len(vals) > 0 && vals[0] != "" {
				attrs = append(attrs, "correlation_id", vals[0])
			}
		}
		if err != nil {
			logger.WarnContext(ctx, "grpc unary request failed", append(attrs, "error", err.Error())...)
		} else {
			logger.InfoContext(ctx, "grpc unary request completed", attrs...)
		}
		return resp, err
	}
}

// UnaryRecoveryInterceptor prevents panics inside gRPC handlers from crashing the server process.
func UnaryRecoveryInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				logger.ErrorContext(ctx, "panic recovered in grpc handler",
					"grpc.method", info.FullMethod,
					"panic", r,
				)
				err = status.Errorf(codes.Internal, "internal server error")
			}
		}()
		return handler(ctx, req)
	}
}

// NewServerOptions returns standard gRPC server options with OpenTelemetry stats handler,
// structured logging, and panic recovery.
func NewServerOptions(logger *slog.Logger) []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			UnaryRecoveryInterceptor(logger),
			UnaryLoggingInterceptor(logger),
		),
	}
}

const defaultServiceConfig = `{
	"loadBalancingPolicy": "round_robin",
	"methodConfig": [{
		"name": [{"service": ""}],
		"timeout": "5s",
		"retryPolicy": {
			"maxAttempts": 3,
			"initialBackoff": "0.1s",
			"maxBackoff": "1s",
			"backoffMultiplier": 2,
			"retryableStatusCodes": ["UNAVAILABLE"]
		}
	}]
}`

// NewClientConn creates a multiplexed HTTP/2 gRPC client connection with OTel propagation,
// round-robin load balancing, and automatic transient UNAVAILABLE retries.
func NewClientConn(target string, extraOpts ...grpc.DialOption) (*grpc.ClientConn, error) {
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithChainUnaryInterceptor(UnaryCorrelationClientInterceptor()),
		grpc.WithDefaultServiceConfig(defaultServiceConfig),
	}
	opts = append(opts, extraOpts...)
	return grpc.NewClient(target, opts...)
}
