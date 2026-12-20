# Notification Service (Go)

Microservicio de notificaciones asíncronas para **FinTech Wallet**, implementado con **Go**, **Arquitectura Hexagonal**, **GORM v2** (`notificationdb`), consumidor **Kafka `franz-go`** (con deduplicación y backoff exponencial), envío SMTP hacia **Maildev** y cliente gRPC hacia `user-service`.

## Puerto
- **HTTP REST**: `:3004` (`PORT`)

## Ejecución Local (sin contenerizar)
```bash
cd backend-go/notification-service
go build -o bin/notification-service ./cmd/server
./bin/notification-service
```
