.PHONY: proto vet build test lint tidy fmt

MODULES := $(shell awk '/^[[:space:]]*\.\/[a-zA-Z0-9_-]+/ { gsub(/^[ \t]+|[ \t]+$$/, "", $$0); print $$0 }' go.work)

proto:
	buf lint
	buf generate

vet:
	@for mod in $(MODULES); do \
		echo "=== go vet $$mod ==="; \
		(cd $$mod && go vet ./...) || exit 1; \
	done

build:
	@for mod in $(MODULES); do \
		echo "=== go build $$mod ==="; \
		(cd $$mod && go build ./...) || exit 1; \
	done

test:
	@for mod in $(MODULES); do \
		echo "=== go test -race $$mod ==="; \
		(cd $$mod && go test -race -shuffle=on -count=1 ./...) || exit 1; \
	done

lint:
	@for mod in $(MODULES); do \
		echo "=== golangci-lint $$mod ==="; \
		(cd $$mod && golangci-lint run --config ../.golangci.yml ./...) || exit 1; \
	done

tidy:
	@for mod in $(MODULES); do \
		echo "=== go mod tidy $$mod ==="; \
		(cd $$mod && go mod tidy) || exit 1; \
	done
	go work sync

fmt:
	gofmt -s -w .
