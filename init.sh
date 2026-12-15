#!/bin/bash
set -e

echo "=== Fintech Wallet Harness Initialization ==="

echo "=== Frontend Lint & Build ==="
pnpm --filter ./frontend run lint
pnpm --filter ./frontend run build

echo "=== NestJS Microservices Build & Unit Tests ==="
pnpm --filter ./backend-nestjs/* run build
pnpm --filter ./backend-nestjs/* run test

if command -v helm >/dev/null 2>&1; then
  echo "=== Helm Lint ==="
  helm lint k8s/helm/fintech-wallet
fi

echo "=== Verification Complete ==="
echo ""
echo "Next steps:"
echo "1. Read feature_list.json to see current feature state"
echo "2. Pick ONE unfinished feature to work on"
echo "3. Implement only that feature"
echo "4. Re-run ./init.sh (and pnpm --filter ./backend-nestjs/* run lint) before claiming done"
