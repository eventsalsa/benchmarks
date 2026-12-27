BACKEND_DIR := services/backend
LOCAL_COMPOSE_PROJECT := iter14-treasury-ledger
LOCAL_COMPOSE_FILE := infra/local/compose.yaml
LOCAL_ENV_FILE := infra/local/.env
BUILD_TAGS := integration
BASE_REF ?= main

.PHONY: help fmt fmt-check vet lint arch generate generate-check test test-integration test-e2e security specs-check events-check choreo-check buf-lint buf-breaking check build up down logs

help:
	@grep -E '^[a-zA-Z0-9_-]+:.*?##' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-20s %s\n", $$1, $$2}'

fmt: ## Format Go code
	gofmt -w $(BACKEND_DIR)

fmt-check: ## Verify Go code formatting
	@unformatted="$$(gofmt -l $(BACKEND_DIR))"; \
	if [ -n "$$unformatted" ]; then echo "Unformatted files:"; echo "$$unformatted"; exit 1; fi

vet: ## Run go vet with shared build tags
	cd $(BACKEND_DIR) && go vet -tags=$(BUILD_TAGS) ./...

lint: ## Run golangci-lint with shared .golangci.yml (build tags included)
	cd $(BACKEND_DIR) && golangci-lint run --config ../../.golangci.yml ./...

arch: ## Verify bounded-context architecture rules
	go-arch-lint check --project-path $(BACKEND_DIR)

generate: ## Run deterministic Go code generators
	cd $(BACKEND_DIR) && go generate ./...

generate-check: generate ## Verify go generate leaves no dirty or untracked files
	@git diff --exit-code -- $(BACKEND_DIR)
	@untracked="$$(git ls-files --others --exclude-standard -- $(BACKEND_DIR))"; \
	if [ -n "$$untracked" ]; then echo "Untracked generated files:"; echo "$$untracked"; exit 1; fi

test: ## Run unit tests with race detector
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration: ## Run real-PostgreSQL integration tests (-tags=integration)
	cd $(BACKEND_DIR) && go test -race -count=1 -tags=$(BUILD_TAGS) ./...

test-e2e: ## Run isolated containerized E2E Venom suite (cold start + teardown)
	./testing/e2e/run.sh

build: ## Build server, worker, and dlq binaries
	cd $(BACKEND_DIR) && go build ./...

security: ## Run gosec and govulncheck
	cd $(BACKEND_DIR) && gosec -exclude-generated ./...
	cd $(BACKEND_DIR) && govulncheck ./...

buf-lint: ## Lint Protobuf contracts when .proto files exist
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos; \
	else \
		echo "No .proto files yet; skipping buf lint"; \
	fi

buf-breaking: ## Check Protobuf breaking changes against BASE_REF when .proto files exist
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf breaking ../../contracts/protos --against "../../.git#branch=$(BASE_REF),subdir=contracts/protos"; \
	else \
		echo "No .proto files yet; skipping buf breaking"; \
	fi

specs-check: ## Check eventsalsa specs when specs/ exists
	@if [ -d specs ]; then \
		eventsalsa check-specs -dir .; \
	else \
		echo "No specs/ directory yet; skipping eventsalsa check-specs"; \
	fi

events-check: ## Check domain event compatibility when specs/ exists
	@if [ -d specs ]; then \
		eventsalsa check-events -dir $(BACKEND_DIR) -against $(BASE_REF); \
	else \
		echo "No specs/ directory yet; skipping eventsalsa check-events"; \
	fi

choreo-check: ## Lint .choreo specs when present
	@if find specs -name '*.choreo' 2>/dev/null | grep -q .; then \
		choreo lint -strict specs; \
	else \
		echo "No .choreo files yet; skipping choreo lint"; \
	fi

check: fmt-check vet lint arch buf-lint specs-check choreo-check test security build ## Run all non-container baseline gates

up: ## Start local dev stack (iter14-treasury-ledger, ports 19200-19203)
	@test -f $(LOCAL_ENV_FILE) || { echo "Missing $(LOCAL_ENV_FILE); copy infra/local/.env.example first"; exit 1; }
	docker compose -p $(LOCAL_COMPOSE_PROJECT) --env-file $(LOCAL_ENV_FILE) -f $(LOCAL_COMPOSE_FILE) up -d --build --wait

down: ## Stop local dev stack (preserves named volume; pass -v manually to wipe)
	docker compose -p $(LOCAL_COMPOSE_PROJECT) -f $(LOCAL_COMPOSE_FILE) down --remove-orphans

logs: ## Tail local dev stack logs
	docker compose -p $(LOCAL_COMPOSE_PROJECT) -f $(LOCAL_COMPOSE_FILE) logs -f
