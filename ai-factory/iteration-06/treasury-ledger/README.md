# treasury-ledger

Monolith-first monorepo for expense approval and payout orchestration, modeled as an Event-Sourced modular monolith with choreography specifications and trace-verified integration tests.

## Repository Layout

```text
specs/                          # Choreography bundle: actors, bounded contexts, scenarios, journeys, domain/infra docs
contracts/protos/               # Versioned public Protobuf contracts (expenses/v1, payouts/v1)
services/backend/               # Go modular monolith (CQRS buses, Event-Sourced persistence, Watermill, consumers)
  cmd/server/                   # Runnable HTTP server entrypoint
  internal/component/expenses/  # Expenses bounded context (domain, public contracts, infra)
  internal/component/payouts/   # Payouts bounded context (domain, public contracts, infra)
  internal/delivery/http/rest/  # Authenticated REST delivery edge and error mapping
  internal/bootstrap/           # Composition root wiring pools, buses, messaging, and consumer daemons
  migrations/                   # Embedded schema-qualified PostgreSQL migrations
  integration_test/             # Flat tagged integration suite with choreo/trace hooks
```

## Bounded Contexts & Invariants

- **Expenses**: validates and submits expenses, attaches receipts, and approves or rejects them with actor-scoped self-approval protection. The `Expense` aggregate snapshots every 5 committed events into `expenses.snapshots`; `expenses.expense_summaries` is updated inline inside the write transaction. Duplicate/idempotent commands emit zero events (`-> noop`).
- **Payouts**: translates the `expenses.integration.expense_approved.v1` contract into a deterministic `QueuePayout` (`payout-<expense_id>`) and drives `BankPayoutGateway` via an outbound HTTP ACL with an `Idempotency-Key` equal to `payout_id`. `400`/`422` responses record `PayoutFailed`; transport errors and `5xx` responses retry and eventually dead-letter. `payouts.payout_ledger` is updated by an async `consumer.TxProjection`; `RetryPayout` re-queues failed payouts and no-ops on queued or executed ones.
- **Contracts & ACLs**: cross-context flows publish `expenses.integration.expense_approved.v1` through the `ExpenseApproved Outbound ACL` to the `ExpenseApproved Inbound ACL` policy `ExpenseApprovedPayoutPolicy`.

## Verification

Run these from the repository root:

```bash
gofmt -l services/backend/
go-arch-lint check --project-path services/backend
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
choreo lint -strict ./specs
```

Run backend build and tests from `services/backend/`:

```bash
go generate ./...
go vet ./...
go vet -tags=integration ./integration_test/...
go test -race -count=1 ./...
go test -tags=integration -c -o /dev/null ./integration_test
```

Integration tests require Docker (testcontainers-go starts PostgreSQL), execute all five `.choreo` scenarios through the real HTTP router, and run additional untraced probes (auth, validation, idempotent contract delivery, retries/DLQ, optimistic concurrency). Export the traced run and verify it against the specs:

```bash
cd services/backend
CHOREO_TRACE_OUT=/tmp/treasury-trace.json go test -tags=integration -count=1 ./integration_test
cd ../..
choreo verify -spec ./specs -trace /tmp/treasury-trace.json
choreo diff -base ./specs -head /tmp/treasury-trace.json
```

`CHOREO_TRACE_OUT` (or `CHOREO_RAW_DIR`) is written after the integration suite completes. The `choreo diff` check must report `+0 / -0 / ~0 nodes, 0 touched flows`.
