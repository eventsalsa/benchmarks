BACKEND_DIR := services/backend
LOCAL_COMPOSE := docker compose -p iter14-library-loans -f infra/local/compose.yaml
BUILD_TAGS := integration

.PHONY: fmt vet lint arch security build test test-integration test-e2e generate buf-lint check-specs check-events dev-up dev-down migrate-status check

fmt:
	@unformatted="$$(cd $(BACKEND_DIR) && gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	cd $(BACKEND_DIR) && go vet -tags=$(BUILD_TAGS) ./...

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...

arch:
	go-arch-lint check --project-path $(BACKEND_DIR)

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./...
	cd $(BACKEND_DIR) && govulncheck ./...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go test -race -count=1 -tags=$(BUILD_TAGS) ./integration_test/...

test-e2e:
	./testing/e2e/run.sh

generate:
	cd $(BACKEND_DIR) && go generate ./...

buf-lint:
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos; \
	else \
		echo "No .proto files yet; skipping buf lint."; \
	fi

check-specs:
	@if [ -d specs ]; then \
		eventsalsa check-specs -dir .; \
	else \
		echo "No specs/ directory yet; skipping eventsalsa check-specs."; \
	fi

check-events:
	@if [ -d specs ]; then \
		eventsalsa check-events -dir .; \
	else \
		echo "No specs/ directory yet; skipping eventsalsa check-events."; \
	fi

dev-up:
	$(LOCAL_COMPOSE) up -d --wait

dev-down:
	$(LOCAL_COMPOSE) down --remove-orphans

migrate-status:
	@echo "Run per-BC goose status once internal/component/<ctx>/infra/migrations/ exists:"
	@echo "  cd $(BACKEND_DIR) && go tool goose -dir internal/component/<ctx>/infra/migrations postgres \"\$$MIGRATOR_DATABASE_URL\" status"

check: fmt vet lint arch build test security buf-lint check-specs check-events
