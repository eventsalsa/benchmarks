BACKEND_DIR := services/backend
LOCAL_COMPOSE := docker compose -p iter13-clinic-queue -f infra/local/compose.yaml

.PHONY: fmt vet lint arch security generate check-specs check-events buf-lint build test test-integration test-e2e up down check

fmt:
	@unformatted="$$(gofmt -l $(BACKEND_DIR))"; \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	cd $(BACKEND_DIR) && go vet ./...

lint:
	cd $(BACKEND_DIR) && golangci-lint run --build-tags=integration ./...

arch:
	go-arch-lint check --project-path $(BACKEND_DIR)

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./...
	cd $(BACKEND_DIR) && govulncheck ./...

generate:
	cd $(BACKEND_DIR) && go generate ./...

buf-lint:
	cd contracts/protos && go -C ../../$(BACKEND_DIR) tool buf lint ../../contracts/protos

check-specs:
	@if [ -d specs ]; then \
		eventsalsa check-specs -dir .; \
	else \
		echo "specs/ not created yet; skipping eventsalsa check-specs"; \
	fi

check-events:
	@if [ -d specs ]; then \
		eventsalsa check-events -dir .; \
	else \
		echo "specs/ not created yet; skipping eventsalsa check-events"; \
	fi

build:
	cd $(BACKEND_DIR) && go build ./...

test:
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration:
	cd $(BACKEND_DIR) && go test -race -count=1 -tags=integration ./integration_test/...

test-e2e:
	./testing/e2e/run.sh

up:
	$(LOCAL_COMPOSE) --env-file infra/local/.env up --build -d

down:
	$(LOCAL_COMPOSE) down --remove-orphans

check: fmt vet arch build test check-specs check-events
