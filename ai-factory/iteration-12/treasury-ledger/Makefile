BACKEND_DIR := services/backend
COMPOSE_FILE := infra/compose.yaml
COMPOSE := docker compose -f $(COMPOSE_FILE)
DATABASE_URL ?= postgres://treasury:treasury@127.0.0.1:18501/treasury_ledger?sslmode=disable

.PHONY: fmt vet build test test-integration arch-lint lint security generate buf-lint migrate-up migrate-down migrate-status up down e2e-up e2e-down e2e check

fmt:
	@cd $(BACKEND_DIR) && out="$$(gofmt -l .)" && test -z "$$out" || (echo "unformatted files: $$out" && exit 1)

vet:
	cd $(BACKEND_DIR) && go vet ./...
	cd $(BACKEND_DIR) && go vet -tags=integration ./integration_test/...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go test -race -count=1 -tags=integration ./integration_test/...

arch-lint:
	go-arch-lint check --project-path $(BACKEND_DIR)

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...
	cd $(BACKEND_DIR) && golangci-lint run --build-tags integration ./integration_test/...

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./...
	cd $(BACKEND_DIR) && govulncheck ./...

generate:
	cd $(BACKEND_DIR) && go generate ./...

buf-lint:
	cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos

migrate-up:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" down

migrate-status:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" status

up:
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) down

e2e-up:
	$(COMPOSE) --profile e2e up -d --build --wait

e2e-down:
	$(COMPOSE) --profile e2e down -v --remove-orphans

e2e:
	$(COMPOSE) --profile e2e up -d --build --wait
	venom run testing/e2e/api/*.venom.yaml; status=$$?; $(COMPOSE) --profile e2e down -v --remove-orphans; exit $$status

check: fmt vet build test arch-lint
