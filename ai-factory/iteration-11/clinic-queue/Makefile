BACKEND_DIR := services/backend
COMPOSE := docker compose -p iter11-clinic-queue -f infra/compose.yaml
E2E_BASE_URL ?= http://127.0.0.1:18100
DATABASE_URL ?= postgres://clinic:clinic@127.0.0.1:18101/clinic_queue?sslmode=disable

.PHONY: fmt vet lint build test test-integration arch-lint generate migrate-up migrate-status up down logs e2e verify

fmt:
	@unformatted=$$(gofmt -l $(BACKEND_DIR)); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	cd $(BACKEND_DIR) && go vet ./...

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go vet -tags=integration ./... && go test -race -count=1 -tags=integration ./integration_test/...

arch-lint:
	go-arch-lint check --project-path $(BACKEND_DIR)

generate:
	cd $(BACKEND_DIR) && go generate ./...

migrate-up:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-status:
	cd $(BACKEND_DIR) && go tool goose -dir migrations postgres "$(DATABASE_URL)" status

up:
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f

e2e:
	venom run testing/e2e/api/*.venom.yaml --var=base_url=$(E2E_BASE_URL)

verify: fmt vet build test arch-lint
