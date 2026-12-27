.PHONY: fmt vet build test test-integration arch lint security generate buf-lint buf-breaking specs events e2e dev-up dev-down verify

BACKEND_DIR := services/backend
LOCAL_COMPOSE := docker compose -p iter13-treasury-ledger -f infra/local/compose.yaml

fmt:
	@test -z "$$(gofmt -l $(BACKEND_DIR))" || (echo "Unformatted files:" && gofmt -l $(BACKEND_DIR) && exit 1)

vet:
	cd $(BACKEND_DIR) && go vet ./...

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go test -tags=integration -race -count=1 ./integration_test/...

arch:
	go-arch-lint check --project-path $(BACKEND_DIR)

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./... && govulncheck ./...

generate:
	cd $(BACKEND_DIR) && go generate ./...

buf-lint:
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf lint ../../contracts/protos; \
	else \
		echo "No .proto files yet; skipping buf lint"; \
	fi

buf-breaking:
	@if find contracts/protos -name '*.proto' | grep -q .; then \
		cd $(BACKEND_DIR) && go tool buf breaking ../../contracts/protos --against '../../.git#branch=main,subdir=contracts/protos'; \
	else \
		echo "No .proto files yet; skipping buf breaking"; \
	fi

specs:
	@if [ -d specs ]; then \
		eventsalsa check-specs -dir .; \
	else \
		echo "specs/ absent; skipping eventsalsa check-specs"; \
	fi

events:
	@if [ -d specs ]; then \
		eventsalsa check-events -dir . -against main; \
	else \
		echo "specs/ absent; skipping eventsalsa check-events"; \
	fi

e2e:
	./testing/e2e/run.sh

dev-up:
	$(LOCAL_COMPOSE) up --build --wait

dev-down:
	$(LOCAL_COMPOSE) down --remove-orphans

verify: fmt vet build test arch lint security buf-lint specs
