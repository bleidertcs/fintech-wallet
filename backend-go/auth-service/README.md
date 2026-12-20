# Auth Service (Go)

Microservicio de autenticación, JWT con rotación de Refresh Tokens y detección de reúso, sesiones activas en Redis, bloqueo anti-fuerza bruta (`auth_security_alert` vía Kafka `franz-go`), 2FA TOTP (RFC 6238), verificación por email (SMTP Maildev), RBAC (`ADMIN`) y cliente gRPC hacia `user-service`.

## Puerto
- **HTTP REST**: `:3001` (`PORT`)

## Ejecución Local (sin contenerizar)
```bash
cd backend-go/auth-service
go build -o bin/auth-service ./cmd/server
./bin/auth-service
```
