.DEFAULT_GOAL := check

BACKEND_DIR := services/backend
LOCAL_COMPOSE := docker compose -p iter13-library-loans -f infra/local/compose.yaml
E2E_SCRIPT := ./testing/e2e/run.sh

.PHONY: fmt vet lint test build arch generate buf-lint buf-breaking security specs test-integration test-e2e local-up local-down check

fmt:
	@test -z "$$(gofmt -l $(BACKEND_DIR))" || (gofmt -l $(BACKEND_DIR) && exit 1)

vet:
	cd $(BACKEND_DIR) && go vet ./...

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

build:
	cd $(BACKEND_DIR) && go build ./...

arch:
	go-arch-lint check --project-path $(BACKEND_DIR)

generate:
	cd $(BACKEND_DIR) && go generate ./...

buf-lint:
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos; \
	else \
		echo "buf-lint: no .proto files under contracts/protos yet"; \
	fi

buf-breaking:
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf breaking ../../contracts/protos --against '../../.git#branch=main,subdir=contracts/protos'; \
	else \
		echo "buf-breaking: no .proto files under contracts/protos yet"; \
	fi

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./...
	cd $(BACKEND_DIR) && govulncheck ./...

specs:
	@if [ -d specs ]; then \
		eventsalsa check-specs -dir .; \
	else \
		echo "specs: specs/ not created yet (deferred to eventsalsa-sdd)"; \
	fi

test-integration:
	@if [ -d $(BACKEND_DIR)/integration_test ]; then \
		cd $(BACKEND_DIR) && go test -race -count=1 -tags=integration ./integration_test/...; \
	else \
		echo "test-integration: $(BACKEND_DIR)/integration_test/ not created yet (deferred to eventsalsa-sdd)"; \
	fi

test-e2e:
	$(E2E_SCRIPT)

local-up:
	$(LOCAL_COMPOSE) up -d --wait

local-down:
	$(LOCAL_COMPOSE) down -v --remove-orphans

check: fmt vet build test arch buf-lint specs
