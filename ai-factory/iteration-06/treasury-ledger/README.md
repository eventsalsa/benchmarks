# treasury-ledger

Monolith-first monorepo for expense approval and payout orchestration, modeled as an Event-Sourced modular monolith with choreography specifications and trace-verified integration tests.

## Repository Layout

```text
specs/                          # Choreography bundle: actors, bounded contexts, scenarios, journeys, domain/infra docs
contracts/protos/               # Versioned public Protobuf contracts (expenses/v1, expenses/v2, payouts/v1)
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

- **Expenses**: validates and submits expenses, attaches receipts, and approves or rejects them with actor-scoped self-approval protection. `ApproveExpense` records `cost_center` (trimmed, defaulting blank values to `"GENERAL"`) on the `ExpenseApproved` v2 event. The `Expense` aggregate snapshots every 5 committed events into `expenses.snapshots` at `schema_version = 2`; `expenses.expense_summaries` is updated inline inside the write transaction. Duplicate/idempotent commands emit zero events (`-> noop`).
- **Payouts**: translates the `expenses.integration.expense_approved.v2` contract into a deterministic `QueuePayout` (`payout-<expense_id>`), forwarding `cost_center`, and drives `BankPayoutGateway` via an outbound HTTP ACL with `Idempotency-Key` equal to `payout_id` and the payout's `cost_center` in the request body. `400`/`422` responses record `PayoutFailed`; transport errors and `5xx` responses retry and eventually dead-letter. `payouts.payout_ledger` is updated by an async `consumer.TxProjection` and stores `cost_center` (default `"GENERAL"`); `RetryPayout` re-queues failed payouts preserving `cost_center` and no-ops on queued or executed ones.
- **Day-2 event evolution**: historical `ExpenseApproved` and `PayoutQueued` v1 domain events remain immutable and upcast to v2 during decode (`FromESEventAs[any]` plus v2 `UpcastFrom`), defaulting blank `cost_center` to `"GENERAL"` and blank `currency` to `"USD"`. New approvals and queue/retry commands emit v2 events.
- **Contracts & ACLs**: cross-context flows publish `expenses.integration.expense_approved.v2` through the `ExpenseApproved v2 Outbound ACL` to the `ExpenseApproved v2 Inbound ACL` policy `ExpenseApprovedPayoutPolicy`. `expenses.integration.expense_approved.v1` is retained solely as a deprecated contract tombstone; no active producer or policy uses it.

## Verification

Run these from the repository root:

```bash
gofmt -l services/backend/
go-arch-lint check --project-path services/backend
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
eventsalsa check-events -dir . -against HEAD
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

Integration tests require Docker (testcontainers-go starts PostgreSQL), execute all five `.choreo` scenarios through the real HTTP router, and run additional untraced probes (auth, validation, idempotent contract delivery, retries/DLQ, optimistic concurrency, and historical v1 event replay). Export the traced run and verify it against the specs:

```bash
cd services/backend
CHOREO_TRACE_OUT=/tmp/treasury-trace.json go test -tags=integration -count=1 ./integration_test
cd ../..
choreo verify -spec ./specs -trace /tmp/treasury-trace.json
choreo diff -base ./specs -head /tmp/treasury-trace.json
```

`CHOREO_TRACE_OUT` (or `CHOREO_RAW_DIR`) is written after the integration suite completes. The `choreo diff` check must report `+0 / -0 / ~0 nodes, 0 touched flows`.
