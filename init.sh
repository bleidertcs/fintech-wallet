#!/bin/bash
set -e

echo "=== Fintech Wallet Harness Initialization ==="

echo "=== Frontend Lint & Build ==="
pnpm --filter ./frontend run lint
pnpm --filter ./frontend run build

if [ -f "backend-go/go.work" ]; then
  echo "=== Go Workspace Vet, Build & Tests ==="
  GO_TEST_FLAGS="-shuffle=on -count=1"
  if command -v gcc >/dev/null 2>&1 || command -v clang >/dev/null 2>&1; then
    GO_TEST_FLAGS="-race $GO_TEST_FLAGS"
  fi
  GO_MODULES=$(awk '/^[[:space:]]*\.\/[a-zA-Z0-9_-]+/ { gsub(/^[ \t]+|[ \t]+$/, "", $0); print $0 }' backend-go/go.work)
  for mod in $GO_MODULES; do
    echo "--- Checking backend-go/$mod ---"
    (cd "backend-go/$mod" && go vet ./... && go build ./... && go test $GO_TEST_FLAGS ./...)
    if command -v golangci-lint >/dev/null 2>&1; then
      (cd "backend-go/$mod" && golangci-lint run ./...)
    fi
  done
fi

if [ -d "backend-nestjs" ]; then
  echo "=== Legacy NestJS Microservices Build & Unit Tests (Strangler Fig Coexistence) ==="
  pnpm --filter ./backend-nestjs/* run build
  pnpm --filter ./backend-nestjs/* run test
fi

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
echo "4. Re-run ./init.sh before claiming done"
