BACKEND_DIR := services/backend
PROTOS_DIR  := contracts/protos
INTEGRATION_TAGS := integration

LOCAL_COMPOSE_PROJECT := iter14-clinic-queue
LOCAL_COMPOSE_FILE    := infra/local/compose.yaml

.PHONY: help dev-up dev-down migrate-up generate fmt vet lint arch security \
	test test-integration test-e2e buf-lint specs-check events-check choreo-lint verify

help:
	@echo "Targets:"
	@echo "  dev-up            Start local PostgreSQL + NATS JetStream (project: $(LOCAL_COMPOSE_PROJECT))"
	@echo "  dev-down          Stop local Compose stack"
	@echo "  migrate-up        Run per-BC goose SQL migrations using MIGRATOR_DATABASE_URL"
	@echo "  generate          Run deterministic go generate ./... in $(BACKEND_DIR)"
	@echo "  fmt               Check gofmt formatting"
	@echo "  vet               Run go vet (including -tags=$(INTEGRATION_TAGS))"
	@echo "  lint              Run golangci-lint (build tags configured in .golangci.yml)"
	@echo "  arch              Run go-arch-lint check"
	@echo "  security          Run gosec and govulncheck"
	@echo "  test              Run unit tests (-race -count=1)"
	@echo "  test-integration  Run -tags=$(INTEGRATION_TAGS) suites (-race -count=1)"
	@echo "  test-e2e          Run containerized Venom E2E suite (project: iter14-clinic-queue-e2e)"
	@echo "  buf-lint          Run buf lint when .proto files exist"
	@echo "  specs-check       Run eventsalsa check-specs when specs/ exists"
	@echo "  events-check      Run eventsalsa check-events when domain events exist"
	@echo "  choreo-lint       Run choreo lint -strict when .choreo specs exist"
	@echo "  verify            Run full local baseline verification (excluding E2E)"

dev-up:
	docker compose -p $(LOCAL_COMPOSE_PROJECT) -f $(LOCAL_COMPOSE_FILE) up -d --wait

dev-down:
	docker compose -p $(LOCAL_COMPOSE_PROJECT) -f $(LOCAL_COMPOSE_FILE) down --remove-orphans

migrate-up:
	@set -eu; \
	: "$${MIGRATOR_DATABASE_URL:?MIGRATOR_DATABASE_URL is required (app_migrator role)}"; \
	found=0; \
	for dir in $(BACKEND_DIR)/internal/component/*/infra/migrations; do \
		[ -d "$$dir" ] || continue; \
		set -- "$$dir"/*.sql; \
		[ -e "$$1" ] || continue; \
		found=1; \
		bc=$$(basename "$$(dirname "$$(dirname "$$dir")")"); \
		rel_dir="$${dir#$(BACKEND_DIR)/}"; \
		go -C $(BACKEND_DIR) tool goose -dir "$$rel_dir" -table "public.goose_db_version_$${bc}" postgres "$$MIGRATOR_DATABASE_URL" up; \
	done; \
	if [ "$$found" -eq 0 ]; then \
		echo "no bounded-context SQL migrations present yet"; \
	fi

generate:
	go -C $(BACKEND_DIR) generate ./...

fmt:
	@out=$$(gofmt -l $(BACKEND_DIR)); \
	if [ -n "$$out" ]; then \
		echo "unformatted files:"; \
		echo "$$out"; \
		exit 1; \
	fi

vet:
	go -C $(BACKEND_DIR) vet ./...
	go -C $(BACKEND_DIR) vet -tags=$(INTEGRATION_TAGS) ./...

lint:
	cd $(BACKEND_DIR) && golangci-lint run ./...

arch:
	go-arch-lint check --project-path $(BACKEND_DIR)

security:
	cd $(BACKEND_DIR) && gosec -exclude-generated ./...
	cd $(BACKEND_DIR) && govulncheck ./...

test:
	go -C $(BACKEND_DIR) test -race -count=1 ./...

test-integration:
	go -C $(BACKEND_DIR) test -tags=$(INTEGRATION_TAGS) -race -count=1 ./integration_test/...

test-e2e:
	./testing/e2e/run.sh

buf-lint:
	@if find $(PROTOS_DIR) -name '*.proto' -print -quit | grep -q .; then \
		go -C $(BACKEND_DIR) tool buf lint ../../$(PROTOS_DIR); \
	else \
		echo "no .proto files present yet — skipping buf lint"; \
	fi

specs-check:
	@if [ -d specs ]; then \
		eventsalsa check-specs -dir .; \
	else \
		echo "specs/ omitted — skipping eventsalsa check-specs"; \
	fi

events-check:
	@if find $(BACKEND_DIR)/internal/component -path '*/domain/events/*.go' -print -quit 2>/dev/null | grep -q .; then \
		eventsalsa check-events -dir .; \
	else \
		echo "no domain events present yet — skipping eventsalsa check-events"; \
	fi

choreo-lint:
	@if find specs -name '*.choreo' -print -quit 2>/dev/null | grep -q .; then \
		choreo lint -strict ./specs; \
	else \
		echo "no .choreo specs present yet — skipping choreo lint"; \
	fi

verify: fmt vet lint arch security test test-integration buf-lint specs-check events-check choreo-lint
