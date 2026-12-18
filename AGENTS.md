# AGENTS.md

Project harness for reliable agent-assisted development in **fintech-wallet** (polyglot monorepo: React/Vite `frontend/`, 5 Go 1.24+ microservices in `backend-go/` replacing legacy `backend-nestjs/` via Strangler Fig, PostgreSQL 16 + PgBouncer, Redis 7, Kafka KRaft, SigNoz OTel, and Helm/Kubernetes).

## Startup Workflow

Before writing code:

1. **Confirm working directory** with `pwd`
2. **Read this file** completely
3. **Read active state**: `feature_list.json`, `progress.md`, and `session-handoff.md`
4. **Run `./init.sh`** to verify the baseline environment is healthy
5. **Review recent commits** with `git log --oneline -5`

If baseline verification is failing, repair that first before adding new scope.

## Working Rules

- **One feature at a time**: Pick exactly one unfinished feature from `feature_list.json`
- **Verification required**: Don't claim done without running verification commands
- **Update artifacts**: Before ending session, update `progress.md`, `feature_list.json`, and `session-handoff.md`
- **Stay in scope**: Don't modify files unrelated to the current feature
- **Leave clean state**: Next session must be able to run `./init.sh` immediately
- **Spec-Driven Development (SDD) & financial safety**: Follow `docs/superpowers/specs/2026-12-17-transactions-sdd-parity-spec.md` (`INV-01`..`INV-05` and `SCN-TX-01`..`SCN-QR-03`) before changing transaction/balance flows; serialize external JSON numbers & `[]` empty slices for `frontend/` parity, use `shopspring/decimal` internally (never `float64`), and configure GORM (`gorm.io/driver/postgres`) with `PreferSimpleProtocol: true`, `PrepareStmt: false`, and `SkipDefaultTransaction: true` when connecting through PgBouncer (`:6432`).
- **Local Go execution (no Go containerization or Kubernetes during `go-001`..`go-007`)**: Compile and run Go binaries locally while bringing up supporting infrastructure (Postgres, PgBouncer, Redis, Kafka, Maildev, SigNoz) via Docker/Podman Compose.

## Git & Branching Workflow (GitFlow)

Apply GitFlow after EVERY completed feature (`go-*` / `feat-*`):

1. **Sync base branch first**: `git fetch origin --prune && git checkout main && git pull --ff-only origin main`
2. **Create a dedicated feature branch per task**:
   - `feat/<feat-id>-<short-slug>` (e.g. `feat/go-001-workspace-harness`, `feat/go-002-go-user-service`)
   - `fix/<short-slug>` (bug fixes)
   - `chore/<short-slug>` (tooling, harness, deps, cleanup)
   - `ci/<short-slug>` / `docs/<short-slug>` (pipelines or documentation)
3. **Commit after EVERY finished & verified feature** with Conventional Commits (`feat:`, `fix:`, `chore:`, `ci:`, `docs:`, `refactor:`) to its corresponding feature branch so `release-please` calculates SemVer accurately.
4. **Merge via Pull Request into `main`** once verification passes, then delete the merged branch (`git branch -d <branch>`).
5. **Never commit directly to `main`** or force-push shared branches.

## Required Artifacts

- `feature_list.json` — Feature state tracker (source of truth)
- `progress.md` — Session continuity log
- `init.sh` — Standard startup and verification path
- `session-handoff.md` — Session restart handoff

## Knowledge Graph (`graphify`)

This project has a knowledge graph at `graphify-out/`:
- For codebase or architecture questions, first run `graphify query "<question>"` when `graphify-out/graph.json` exists (`graphify path "<A>" "<B>"` for relationships, `graphify explain "<concept>"` for focused concepts).
- If `graphify-out/wiki/index.md` exists, use it for broad navigation instead of raw source browsing.
- Read `graphify-out/GRAPH_REPORT.md` only for broad architecture review.
- After modifying code files, run `graphify update .` to keep the graph current.

## Definition of Done

A feature is done only when ALL of the following are true:

- [ ] Target behavior is implemented with idiomatic Go tests (`_test.go`) and Swagger/OpenAPI parity
- [ ] Required verification actually ran (tests / race detector / vet / lint / build)
- [ ] Evidence recorded in `feature_list.json` and `progress.md`
- [ ] `graphify update .` ran if code files changed
- [ ] Committed atomically to the GitFlow feature branch (`feat/<id>-<slug>`)
- [ ] Repository remains restartable from `./init.sh`

## End of Session

Before ending a session:

1. Update `progress.md` with current state
2. Update `feature_list.json` with new feature status and evidence
3. Update `session-handoff.md` with blockers, files changed, and next step
4. Commit with a Conventional Commits message to the active GitFlow branch once work is in a safe state
5. Leave repo clean enough for the next session to run `./init.sh` immediately

## Verification Commands

```bash
# Full baseline verification (recommended)
./init.sh
```

Required checks:
- `pnpm --filter ./frontend run lint`
- `pnpm --filter ./frontend run build`
- `cd backend-go/<module> && go vet ./... && go build ./... && go test -race -shuffle=on -count=1 ./...`
- `cd backend-go/<module> && golangci-lint run ./...` (when `golangci-lint` is installed)
- `helm lint k8s/helm/fintech-wallet`
- *(Transitional until `go-007` retires `backend-nestjs/`)*: `pnpm --filter ./backend-nestjs/* run build && pnpm --filter ./backend-nestjs/* run test`

## Escalation

If you encounter:
- **Architecture decisions**: Consult `README.md` or `docs/superpowers/specs/`, otherwise ask the user
- **Unclear requirements**: Check `feature_list.json` or ask the user
- **Repeated test failures**: Update `progress.md`, flag for human review
- **Scope ambiguity**: Re-read `feature_list.json` for definition of done

Before any Go coding, review, debugging, troubleshooting, or setup task, load the `samber/cc-skills-golang@golang-how-to` skill first — it routes to whichever other Go skills the task needs.

## Required Go skills

The following Go skills MUST always be applied when working on this project. Load them at the start of every Go-related task, regardless of whether the user explicitly mentions them.

- `samber/cc-skills-golang@golang-code-style`
- `samber/cc-skills-golang@golang-naming`
- `samber/cc-skills-golang@golang-design-patterns`
- `samber/cc-skills-golang@golang-error-handling`
- `samber/cc-skills-golang@golang-safety`
- `samber/cc-skills-golang@golang-security`
- `samber/cc-skills-golang@golang-concurrency`
- `samber/cc-skills-golang@golang-context`
- `gorm-development`
- `samber/cc-skills-golang@golang-grpc`
- `samber/cc-skills-golang@golang-observability`
- `samber/cc-skills-golang@golang-testing`
