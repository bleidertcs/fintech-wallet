# Session Progress Log

## Current State

**Last Updated:** 2026-12-18 20:24
**Session ID:** ccc51bc0-842b-48f1-8b0c-c0b39685778c
**Active Feature:** go-003 - Completed (Ready for go-004)

## Status

### What's Done

- [x] `feat-001`..`feat-004` completed on NestJS baseline (`main` at `eff4351`, archived as tag `nestjs-final-v1.4.0`)
- [x] `go-001` Go Harness Upgrade, Workspace Bootstrap (`go.work`), Shared `pkg` & `user/v1` gRPC Proto (`feat/go-001-workspace-harness`, commit `3237b78` + `a94444c`)
- [x] `go-002` Migrate `user-service` to Go (`feat/go-002-go-user-service`, commit `b02e11e`)
- [x] `go-003` Migrate `auth-service` to Go (`feat/go-003-go-auth-service`):
  - Registered `./auth-service` in `backend-go/go.work`.
  - Implemented Hexagonal layers: `internal/config`, `internal/domain`, `internal/port`, `internal/service` (BCrypt cost 10, refresh rotation + reuse detection, brute-force lockout 5 attempts/15m -> HTTP 429 + Kafka `auth_security_alert`, active sessions, TOTP RFC 6238), `internal/adapter/secondary/{postgres,redis,kafka,smtp,grpcclient,security}`, `internal/adapter/primary/http` (1:1 REST parity + ADMIN RBAC), and `cmd/server/main.go` (manual DI + graceful shutdown).
  - Verified with security unit tests and HTTP `httptest` suite (100% PASS).

### What's In Progress

- [ ] Ready to start `go-004` (`feat/go-004-go-notification-service`): Migrate `notification-service` to Go (Hexagonal + GORM + `franz-go` Kafka Consumer + Maildev SMTP + REST).

### What's Next

1. Branch `feat/go-004-go-notification-service` and migrate `notification-service` to Go
2. Proceed through `go-005` (`worker-service`), `go-006` (`transaction-service` SDD parity), and `go-007` (local E2E + NestJS retirement)

## Blockers / Risks

- [ ] Windows host lacks `gcc`/`clang` for `-race` CGO detector; `init.sh` automatically enables `-race` when `gcc`/`clang` is present and runs `-shuffle=on -count=1` on Windows.

## Decisions Made

- **JWT Base64 Secret Parity**: `auth-service` decodes `JWT_SECRET` as base64 (fallback UTF-8) and emits `sub`, `role`, `userId` (string), `type` (`access`/`refresh`), `jti`, `familyId`, `sessionId` matching NestJS `JwtUtil` 1:1.
- **gRPC Profile Provisioning**: `Register` calls `user-service` `CreateUserProfile` with `10000.00 VES` default (`SDD INV-04`).
- **Stdlib `net/smtp`**: Used directly for Maildev verification email without adding external SMTP dependencies.

## Files Modified This Session

- `backend-go/go.work` - Added `./auth-service`
- `backend-go/auth-service/**` - Full Go Hexagonal `auth-service` implementation + security tests + `README.md`
- `feature_list.json`, `progress.md`, `session-handoff.md` - Marked `go-003` done

## Evidence of Completion

- [x] `cd backend-go/auth-service && go mod tidy && go vet ./... && go build ./... && go test -shuffle=on -count=1 -v ./...`: **100% PASS** (`service`, `http`)
- [x] `node .agents/skills/harness-creator/scripts/validate-harness.mjs --target .`: **100/100**

## Notes for Next Session

Branch `feat/go-004-go-notification-service` and implement `backend-go/notification-service` (`go-004`).
