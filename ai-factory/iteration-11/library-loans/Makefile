BACKEND_DIR := services/backend
COMPOSE_FILE := infra/compose.yaml
COMPOSE_PROJECT := iter11-library-loans
COMPOSE := docker compose -p $(COMPOSE_PROJECT) -f $(COMPOSE_FILE)
VENOM_API_DIR := testing/e2e/api

.PHONY: help fmt vet build test test-integration arch lint generate buf-lint check up down logs e2e

help: ## Show available targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

fmt: ## Check Go formatting
	cd $(BACKEND_DIR) && test -z "$$(gofmt -l .)"

vet: ## Run go vet
	cd $(BACKEND_DIR) && go vet ./...

build: ## Build server and worker binaries
	cd $(BACKEND_DIR) && go build ./...

test: ## Run unit tests with race detector
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration: ## Run PostgreSQL integration tests (-tags=integration)
	cd $(BACKEND_DIR) && go vet -tags=integration ./integration_test/...
	cd $(BACKEND_DIR) && go test -race -count=1 -tags=integration ./integration_test/...

arch: ## Check Clean Architecture boundaries with go-arch-lint
	go-arch-lint check --project-path $(BACKEND_DIR)

lint: ## Run golangci-lint on backend module
	cd $(BACKEND_DIR) && golangci-lint run ./...

generate: ## Run deterministic Go codegen (buf / ogen)
	cd $(BACKEND_DIR) && go generate ./...

buf-lint: ## Lint protobuf contracts when present
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos; \
	else \
		echo "No .proto files yet; skipping buf lint."; \
	fi

check: fmt vet build test arch lint buf-lint ## Run baseline static and unit checks

up: ## Start local Docker Compose stack (PostgreSQL + NATS JetStream + server + worker)
	$(COMPOSE) up -d --build --wait

down: ## Stop local Docker Compose stack and remove volumes
	$(COMPOSE) down -v

logs: ## Follow Compose stack logs
	$(COMPOSE) logs -f

e2e: ## Run Venom E2E API suite against running Compose stack
	venom run $(VENOM_API_DIR)/*.venom.yml
