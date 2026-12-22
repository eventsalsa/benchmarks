# Treasury Ledger (`iteration-08`)

Event-Sourced modular monolith built with `eventsalsa` (`v0.0.17` kit), `choreo` (`v0.0.19`), `choreo/trace` (`v0.0.10`), `consumer` (`v0.9.1`), `cqrs` (`v0.0.5`), `snapshot` (`v0.0.5`), `watermill-sql/v4`, `protobuf`, and contract-first OpenAPI + `ogen`.

## Layout

```text
specs/                         # Context-scoped .choreo specs, living domain.md rules, infra.md, scenarios, journeys
contracts/
  openapi/treasury/v1/         # OpenAPI contract driving ogen HTTP server generation
  protos/expenses/{v1,v2}/     # Protobuf integration contracts (v1 tombstone retained, v2 active)
services/backend/
  cmd/server/                  # Runnable HTTP REST + signed webhook entrypoint (graceful shutdown)
  cmd/worker/                  # Runnable background worker: consumer daemons, forwarder, Watermill router
  migrations/                  # Embedded SQL migrations (expenses, payouts, unpartitioned BYTEA outbox)
  internal/shared/             # Stdlib-only shared logger adapter
  internal/component/expenses/ # Event-Sourced expenses BC (snapshot every 5, inline expense_summaries)
  internal/component/payouts/  # Event-Sourced payouts BC (TxReactor multi-command outbox, async payout_ledger)
  internal/delivery/http/      # Thin ogen REST handlers, Bearer SecurityHandler, raw-body HMAC webhook middleware
  internal/bootstrap/          # Composition root wiring pools, buses, modules, and messaging
  integration_test/            # Flat testcontainers-go PG suite with test-only choreo/trace instrumentation
```

## Bounded Contexts & Highlights

- **`expenses`**: Submit expenses, attach receipts, approve/reject with actor-scoped self-approval protection (`approver_id != submitter_id`), receipt threshold (`> 10000` cents), idempotent no-ops, snapshots every 5 committed events, inline `expense_summaries` projection decoded through `eventmap-gen` (`FromESEventAs[any]`), and outbound relay publishing `expenses.integration.expense_approved.v2` (`v1` retained as a deprecated contract tombstone).
- **`payouts`**: Translates `expense_approved.v2` into deterministic `QueuePayout` (`payout-<expense_id>`). `PayoutDispatchPolicy` runs as a `consumer.TxReactor` committing `PrepareBankSubmission` (`Payout`) and `RecordPayoutAudit` (`PayoutAudit`) atomically into `public.outbox_messages` (`BYTEA` + `outbox_offsets`, `InitializeSchema: false`) with `eventsalsa.dev/cqrs/messaging` headers, relayed by `watermill/components/forwarder` to independent command topics with per-handler middleware (`PoisonQueueWithFilter -> Retry -> Recoverer`). Calls outbound-only `BankPayoutGateway` with `Idempotency-Key: <payout_id>`, handles signed inbound `BankWebhook` callbacks, exposes dual-initiated `RetryPayout` (`FinanceOps` actor and `PayoutRetryPolicy`), and updates async `consumer.TxProjection` `payout_ledger`.
- **Day-2 Evolution (`v1 -> v2`)**: `ExpenseApproved` and `PayoutQueued` evolve from frozen `v1` to `v2` adding `currency` (default blank to `"USD"`) and `cost_center` (default blank to `"GENERAL"`). Historical `v1` rows remain immutable and upcast cleanly on decode.

## HTTP API (`contracts/openapi/treasury/v1/openapi.yaml`)

| Method | Path | Auth / Role | Command / Query |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/expenses` | Bearer (`employee`) | `SubmitExpense` |
| `POST` | `/api/v1/expenses/{expenseId}/receipts` | Bearer (`employee`) | `AttachReceipt` |
| `POST` | `/api/v1/expenses/{expenseId}/approve` | Bearer (`manager`) | `ApproveExpense` |
| `POST` | `/api/v1/expenses/{expenseId}/reject` | Bearer (`manager`) | `RejectExpense` |
| `GET` | `/api/v1/expenses` | Bearer (any role) | `ListExpenseSummaries` |
| `GET` | `/api/v1/expenses/{expenseId}` | Bearer (any role) | `GetExpenseSummary` |
| `GET` | `/api/v1/payouts` | Bearer (any role) | `ListPayoutLedgerEntries` |
| `GET` | `/api/v1/payouts/{payoutId}` | Bearer (any role) | `GetPayoutLedgerEntry` |
| `POST` | `/api/v1/payouts/{payoutId}/retry` | Bearer (`finance_ops`) | `RetryPayout` |
| `POST` | `/api/v1/webhooks/bank` | HMAC-SHA256 (`X-Bank-Signature`) | `RecordBankWebhook` |

## Verification Commands

```bash
# From project root
buf lint contracts/protos
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
choreo lint -strict ./specs

# From services/backend
go generate ./...
test -z "$(gofmt -l .)"
go vet ./...
go vet -tags=integration ./...
go test -race -count=1 ./...
go build ./cmd/server ./cmd/worker
go-arch-lint check

# Live PostgreSQL integration suite + choreography conformance (requires Docker)
CHOREO_TRACE_OUT=/tmp/trace.json go test -p 1 -race -count=1 -tags=integration ./integration_test
cd ../..
choreo verify -spec ./specs -trace /tmp/trace.json
choreo diff -base ./specs -head /tmp/trace.json
```
