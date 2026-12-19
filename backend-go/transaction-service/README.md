# transaction-service (Go)

Hexagonal Go migration of `backend-nestjs/transaction-service` (port `:3003`, `transactiondb` via PgBouncer `:6432`) with strict 1:1 parity against `docs/superpowers/specs/2026-12-17-transactions-sdd-parity-spec.md`.

## Implemented Guarantees
- **INV-01**: Exact `shopspring/decimal` arithmetic internally; JSON `number` externally.
- **INV-02**: Empty list endpoints always serialize `[]` (never `null`).
- **INV-03**: NestJS-compatible error payloads `{ statusCode, message, error }`.
- **INV-05**: Strict JSON decoding rejecting unknown fields (`DisallowUnknownFields`).
- **Unified CQRS**: `POST /transactions/transfer` and `PUT /transactions/requests/{id}/accept` share `TransferMoney`.
- **SAGA Compensation**: Retries credit reversal (3x backoff) if recipient credit fails after debit.
- **Idempotency**: Redis `transaction:idempotency:<key>` (`SET NX`) + PostgreSQL `idempotency_records` (`request_hash` SHA-256 + `response`). Conditional lock release on pre-commit errors.
- **Transactional Outbox**: `clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}` + dual Kafka envelope (`transfer_completed`).
- **Dynamic Single-Use QR**: `POST /transactions/qr-intent`, `GET /transactions/qr-intent/{intentId}`, atomic `GETDEL` consumption via `qrIntentId`.

## Local Verification
```bash
cd backend-go/transaction-service
go mod tidy
go vet ./...
go build ./...
go test -shuffle=on -count=1 -v ./...
```
