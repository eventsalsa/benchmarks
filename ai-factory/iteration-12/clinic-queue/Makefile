COMPOSE_FILE    ?= infra/docker/compose.yaml
COMPOSE_PROJECT ?= iter12-clinic-queue
COMPOSE         := docker compose -p $(COMPOSE_PROJECT) -f $(COMPOSE_FILE)

BACKEND_DIR     := services/backend
BACKEND_PORT    ?= 18400
POSTGRES_PORT   ?= 18432
NATS_PORT       ?= 18422
NATS_MON_PORT   ?= 18423

DATABASE_URL    ?= postgres://clinic:clinic@127.0.0.1:$(POSTGRES_PORT)/clinic_queue?sslmode=disable
NATS_URL        ?= nats://127.0.0.1:$(NATS_PORT)
API_BASE_URL    ?= http://127.0.0.1:$(BACKEND_PORT)

.PHONY: up down reset-db logs migrate-up migrate-status \
        generate fmt vet build test test-integration arch-lint lint security check \
        buf-lint e2e-api

up:
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) down

reset-db:
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f

migrate-up:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-status:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" status

generate:
	cd $(BACKEND_DIR) && go generate ./...

fmt:
	cd $(BACKEND_DIR) && test -z "$$(gofmt -l .)"

vet:
	cd $(BACKEND_DIR) && go vet ./...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go vet -tags=integration ./... && go test -race -count=1 -tags=integration ./integration_test/...

arch-lint:
	go-arch-lint check --project-path $(BACKEND_DIR)

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./... && govulncheck ./...

buf-lint:
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos; \
	else \
		echo "No .proto files found under contracts/protos; skipping buf lint."; \
	fi

check: fmt vet build test arch-lint buf-lint

e2e-api:
	@if find testing/e2e/api -maxdepth 2 \( -name '*.yml' -o -name '*.yaml' \) | grep -q .; then \
		venom run --var="base_url=$(API_BASE_URL)" --var="nats_url=$(NATS_URL)" testing/e2e/api/*.y*ml; \
	else \
		echo "No Venom E2E suites found under testing/e2e/api; skipping."; \
	fi
