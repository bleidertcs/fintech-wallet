# User Service (Go)

Microservicio de perfiles financieros, saldos, límites diarios y servidor gRPC (`user.v1.UserService`) para **FinTech Wallet**, implementado con **Go**, **Arquitectura Hexagonal**, **GORM v2** (`PreferSimpleProtocol: true` para PgBouncer), **`shopspring/decimal`** y **OpenTelemetry/slog**.

## Puertos
- **HTTP REST**: `:3002` (`PORT`)
- **gRPC**: `:50051` (`GRPC_PORT`)

## Variables de Entorno
- `PORT` (default `3002`)
- `GRPC_PORT` (default `50051`)
- `DATABASE_URL` (default `postgresql://postgres:12345@localhost:6432/userdb?schema=public&pgbouncer=true&sslmode=disable`)
- `OTEL_SERVICE_NAME` (default `user-service`)
- `OTEL_EXPORTER_OTLP_ENDPOINT` (ej. `http://localhost:4318`)

## Ejecución Local (sin contenerizar)
```bash
cd backend-go/user-service
go build -o bin/user-service ./cmd/server
./bin/user-service
```
