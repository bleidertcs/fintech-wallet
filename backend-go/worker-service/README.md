# worker-service (Go)

Hexagonal Go migration of `backend-nestjs/worker-service` (port `:3005`, `workerdb` on PostgreSQL `postgres-support`).

## Responsibilities
- Asynchronous PDF bank statement jobs (`statement_jobs`) rendered with pure-Go `go-pdf/fpdf` (A4).
- Individual transaction PDF receipts (`GET /worker/receipts/{transactionId}/pdf`, A5) with `transaction-service` lookup and query-hint fallback.
- Kafka consumer (`worker-group`, topic `transfer_completed`, dual envelope parser) persisting `audit_logs` and routing unprocessable messages to DLQ (`transfer-events-dlq`).

## Local Verification
```bash
cd backend-go/worker-service
go mod tidy
go vet ./...
go build ./...
go test -shuffle=on -count=1 -v ./...
```

## Endpoints
- `GET /health`, `GET /health/live`, `GET /health/ready`
- `GET /worker/health`
- `POST /worker/statements/request` (`body.userId` or `?userId=`)
- `GET /worker/statements/{jobId}`
- `GET /worker/statements/user/{userId}`
- `GET /worker/statements/{jobId}/download`
- `GET /worker/receipts/{transactionId}/pdf`
- `GET /worker/audit/user/{userId}`
