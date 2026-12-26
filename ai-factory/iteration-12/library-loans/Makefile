BACKEND_DIR := services/backend
PROTOS_DIR := contracts/protos
COMPOSE := docker compose -p iter12-library-loans -f infra/compose.yaml
E2E_DIR := testing/e2e/api
E2E_BASE_URL ?= http://127.0.0.1:18601

.PHONY: fmt vet build test test-integration arch lint security generate buf-lint migrate-status dev-up dev-down e2e-up e2e-down e2e check

fmt:
	cd $(BACKEND_DIR) && test -z "$$(gofmt -l .)"

vet:
	cd $(BACKEND_DIR) && go vet ./...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go test -race -count=1 -tags=integration ./integration_test/...

arch:
	go-arch-lint check --project-path $(BACKEND_DIR)

lint:
	cd $(BACKEND_DIR) && golangci-lint run

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./... && govulncheck ./...

generate:
	cd $(BACKEND_DIR) && go generate ./...

buf-lint:
	@if find $(PROTOS_DIR) -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../$(PROTOS_DIR); \
	else \
		echo "No .proto files yet; skipping buf lint"; \
	fi

migrate-status:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$${DATABASE_URL:-postgres://library:library@127.0.0.1:18600/library_loans?sslmode=disable}" status

dev-up:
	$(COMPOSE) up -d --wait

dev-down:
	$(COMPOSE) down --remove-orphans

e2e-up:
	$(COMPOSE) --profile app up -d --build --wait

e2e-down:
	$(COMPOSE) --profile app down --volumes --remove-orphans

e2e: e2e-up
	@trap '$(COMPOSE) --profile app down --volumes --remove-orphans; rm -f venom*.log' EXIT; \
	if find $(E2E_DIR) -name '*.yml' -o -name '*.yaml' | grep -q .; then \
		COMPOSE_FILE=infra/compose.yaml venom run --var base_url=$(E2E_BASE_URL) $(E2E_DIR)/*.y*ml; \
	else \
		echo "No Venom suites yet; verifying server health endpoint at $(E2E_BASE_URL)/healthz"; \
		curl -fsS "$(E2E_BASE_URL)/healthz"; \
		echo ""; \
	fi

check: fmt vet build test arch lint security buf-lint
