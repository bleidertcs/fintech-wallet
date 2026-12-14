# AGENTS.md

Project harness for reliable agent-assisted development in **fintech-wallet** (`pnpm` monorepo: React/Vite frontend, 5 NestJS microservices, Kafka/PostgreSQL/Redis, and Helm/Kubernetes).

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

## Git & Branching Workflow

Use short-lived branches off `main` (never accumulate unrelated features in long-lived branches):

1. **Sync `main` first**: `git fetch origin --prune && git checkout main && git pull --ff-only origin main`
2. **Create a feature branch per task**:
   - `feat/<feat-id>-<short-slug>` (new features, e.g. `feat/feat-002-backend-eslint-gate`)
   - `fix/<short-slug>` (bug fixes)
   - `chore/<short-slug>` (tooling, harness, deps, cleanup)
   - `ci/<short-slug>` / `docs/<short-slug>` (pipelines or documentation)
3. **Commit atomically with Conventional Commits** (`feat:`, `fix:`, `chore:`, `ci:`, `docs:`, `refactor:`) so `release-please` calculates SemVer accurately.
4. **Merge via Pull Request into `main`** once CI passes, then delete the merged branch (`git branch -d <branch>`).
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

- [ ] Target behavior is implemented
- [ ] Required verification actually ran (tests / lint / build)
- [ ] Evidence recorded in `feature_list.json` and `progress.md`
- [ ] `graphify update .` ran if code files changed
- [ ] Repository remains restartable from `./init.sh`

## End of Session

Before ending a session:

1. Update `progress.md` with current state
2. Update `feature_list.json` with new feature status and evidence
3. Update `session-handoff.md` with blockers, files changed, and next step
4. Commit with a Conventional Commits message once work is in a safe state
5. Leave repo clean enough for the next session to run `./init.sh` immediately

## Verification Commands

```bash
# Full baseline verification (recommended)
./init.sh
```

Required checks:
- `pnpm --filter ./frontend run lint`
- `pnpm --filter ./frontend run build`
- `pnpm --filter ./backend-nestjs/* run build`
- `pnpm --filter ./backend-nestjs/* run test`
- `pnpm --filter ./backend-nestjs/* run lint`
- `helm lint k8s/helm/fintech-wallet`

## Escalation

If you encounter:
- **Architecture decisions**: Consult `README.md` or `docs/superpowers/specs/`, otherwise ask the user
- **Unclear requirements**: Check `feature_list.json` or ask the user
- **Repeated test failures**: Update `progress.md`, flag for human review
- **Scope ambiguity**: Re-read `feature_list.json` for definition of done
