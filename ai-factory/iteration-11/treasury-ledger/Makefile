BACKEND_DIR := services/backend
COMPOSE_FILE := infra/compose/docker-compose.yml
COMPOSE_PROJECT := iter11-treasury-ledger
COMPOSE := docker compose -p $(COMPOSE_PROJECT) -f $(COMPOSE_FILE)

DB_DSN ?= postgres://treasury:treasury@127.0.0.1:18201/treasury_ledger?sslmode=disable
API_BASE_URL ?= http://127.0.0.1:18200

.PHONY: fmt vet build test test-integration arch-lint generate migrate-up migrate-status up down e2e verify

fmt:
	cd $(BACKEND_DIR) && test -z "$$(gofmt -l .)"

vet:
	cd $(BACKEND_DIR) && go vet ./...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go test -race -tags=integration -count=1 ./integration_test/...

arch-lint:
	go-arch-lint check --project-path $(BACKEND_DIR)

generate:
	cd $(BACKEND_DIR) && go generate ./...

migrate-up:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DB_DSN)" up

migrate-status:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DB_DSN)" status

up:
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) down --remove-orphans

e2e:
	venom run testing/e2e/api/*.yml --var base_url=$(API_BASE_URL)

verify: fmt vet build test arch-lint
