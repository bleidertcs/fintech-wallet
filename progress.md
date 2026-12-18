# Session Progress Log

## Current State

**Last Updated:** 2026-12-18 09:53
**Session ID:** ccc51bc0-842b-48f1-8b0c-c0b39685778c
**Active Feature:** go-002 - Completed (Ready for go-003)

## Status

### What's Done

- [x] `feat-001`..`feat-004` completed on NestJS baseline (`main` at `eff4351`)
- [x] `go-001` Go Harness Upgrade, Workspace Bootstrap (`go.work`), Shared `pkg` (GORM + PgBouncer) & `user/v1` gRPC Proto (`feat/go-001-workspace-harness`, commit `3237b78` + skills/graphify `a94444c`)
- [x] `go-002` Migrate `user-service` to Go (`feat/go-002-go-user-service`):
  - Registered `./user-service` in `backend-go/go.work`.
  - Implemented Hexagonal layers: `internal/config`, `internal/domain` (`shopspring/decimal`), `internal/port`, `internal/service`, `internal/adapter/secondary/postgres` (GORM v2 + 15s TTL cache + atomic conditional debit `WHERE id = ? AND balance >= ?`), `internal/adapter/primary/http` (chi REST 1:1 parity, SDD `INV-01`..`INV-03`), `internal/adapter/primary/grpc` (`user.v1.UserService` + `grpc_health_v1`, SDD `INV-04` `10000.00 VES` default), and `cmd/server/main.go` (manual DI + graceful shutdown).
  - Verified with unit tests, HTTP `httptest`, and gRPC `bufconn` E2E tests.

### What's In Progress

- [ ] Ready to start `go-003` (`feat/go-003-go-auth-service`): Migrate `auth-service` to Go (Hexagonal + GORM + JWT Refresh Rotation, 2FA TOTP, Sessions, Brute-Force Lockout & gRPC Client).

### What's Next

1. Branch `feat/go-003-go-auth-service` and migrate `auth-service` to Go
2. Proceed through `go-004` (`notification-service`), `go-005` (`worker-service`), `go-006` (`transaction-service` SDD parity), and `go-007` (local E2E + NestJS retirement)

## Blockers / Risks

- [ ] Windows host lacks `gcc`/`clang` for `-race` CGO detector; `init.sh` automatically enables `-race` when `gcc`/`clang` is present and runs `-shuffle=on -count=1` on Windows.

## Decisions Made

- **GORM v2 + PgBouncer (`PreferSimpleProtocol: true`) + `shopspring/decimal`** verified in `user-service` with exact JSON numeric DTO serialization (`INV-01`).
- **gRPC `UpdateBalance`** returns `codes.FailedPrecondition` on overdraft and `codes.NotFound` on missing profile.

## Files Modified This Session

- `backend-go/go.work` - Added `./user-service`
- `backend-go/user-service/**` - Full Go Hexagonal `user-service` implementation + tests + `README.md`
- `feature_list.json`, `progress.md`, `session-handoff.md` - Marked `go-002` done

## Evidence of Completion

- [x] `cd backend-go/user-service && go mod tidy && go vet ./... && go build ./... && go test -shuffle=on -count=1 -v ./...`: **100% PASS** (`service`, `http`, `grpc` `bufconn`)
- [x] `node .agents/skills/harness-creator/scripts/validate-harness.mjs --target .`: **100/100**

## Notes for Next Session

Branch `feat/go-003-go-auth-service` and implement `backend-go/auth-service` (`go-003`) using `userv1.NewUserServiceClient` over `grpcx.NewClientConn`.
