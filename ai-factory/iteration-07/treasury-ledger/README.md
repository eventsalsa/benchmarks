# Treasury Ledger (Iteration 7)

Event-Sourced modular monolith built with `eventsalsa v0.0.14`, `choreo v0.0.18`, `choreo/trace v0.0.9`, Watermill, Protobuf, and PostgreSQL.

## Bounded Contexts

- **`expenses`** (`services/backend/internal/component/expenses/`): Employee reimbursement submissions, receipt attachments, and manager approve/reject decisions with actor-scoped self-approval protection. `Expense` snapshots every 5 committed events (`snapshot every 5`), updates inline `expenses.expense_summaries`, accepts optional `cost_center` (blank defaults to `"GENERAL"`), emits `ExpenseApproved` v2 (upcasting v1 with blank `currency` -> `"USD"` and blank `cost_center` -> `"GENERAL"`), and relays `expenses.integration.expense_approved.v2` via an outbox-free `consumer.Reactor` (`expenses.integration.expense_approved.v1` is retained as a `deprecated` contract tombstone).
- **`payouts`** (`services/backend/internal/component/payouts/`): Subscribes to `expenses.integration.expense_approved.v2` over Watermill (`PoisonQueueWithFilter -> Retry -> Recoverer`, DLQ `payouts.dlq`), translates approvals into deterministic `QueuePayout` (`payout-<expense_id>`), emits `PayoutQueued` v2 (upcasting v1 with blank `currency` -> `"USD"` and blank `cost_center` -> `"GENERAL"`), calls outbound `BankPayoutGateway` with `Idempotency-Key: <payout_id>` (`400`/`422` -> `FailPayout`, `429`/`5xx`/transport -> retry + DLQ), handles signed inbound `BankWebhook` callbacks (`external BankWebhook { dispatches RecordBankWebhook via "Bank Webhook ACL" }`), supports dual-origin `RetryPayout` (`FinanceOps` actor and `PayoutRecoveryPolicy`), and updates async `consumer.TxProjection` `payouts.payout_ledger`.

## Layout

```text
treasury-ledger/
├── contracts/protos/expenses/
│   ├── v1/events.proto          # Deprecated v1 tombstone contract
│   └── v2/expense_approved_v2.proto
├── specs/
│   ├── infra.md
│   ├── expenses/                # expenses.choreo, domain.md, scenarios/
│   ├── payouts/                 # payouts.choreo, domain.md
│   └── journeys/                # expense-reimbursement.choreo, expense-reimbursement.md
└── services/backend/
    ├── .go-arch-lint.yml
    ├── go.mod
    ├── migrations/              # 0001..0010 embedded SQL migrations
    ├── cmd/server/main.go
    ├── internal/
    │   ├── shared/              # stdlib-only currency validation
    │   ├── component/expenses/  # domain/, public/, infra/
    │   ├── component/payouts/   # domain/, public/, infra/
    │   ├── delivery/http/       # auth, error mapping, REST & webhook handlers
    │   └── bootstrap/           # pools, buses, module stacks, app lifecycle
    └── integration_test/        # testcontainers PostgreSQL 17 + choreo/trace suite
```

## HTTP API

Authenticated REST endpoints require `X-Actor-ID` and `X-Actor-Role` (`employee`, `manager`, `finance_ops`):

- `POST /expenses` (`employee`) — Submit an expense
- `POST /expenses/{id}/receipts` (`employee`) — Attach a receipt (duplicate `receipt_id` with same `storage_key` is a no-op)
- `POST /expenses/{id}/approve` (`manager`) — Approve an expense (optional `{"cost_center": "..."}`; self-approval rejected)
- `POST /expenses/{id}/reject` (`manager`) — Reject an expense with `{"reason": "..."}` (self-approval rejected)
- `GET /expenses`, `GET /expenses/{id}` — Query inline `expense_summaries`
- `POST /payouts/{id}/retry` (`finance_ops`) — Manually retry a `FAILED` or `DEFERRED` payout (max 3 attempts total)
- `GET /payouts`, `GET /payouts/{id}` — Query async `payout_ledger`
- `POST /webhooks/bank` — Signed bank webhook (`X-Bank-Signature: sha256=<hex>` and RFC3339 `X-Bank-Timestamp` within 5 minutes)

## Verification Commands

From `ai-factory/iteration-07/treasury-ledger/`:

```bash
choreo lint -strict ./specs
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
```

From `ai-factory/iteration-07/treasury-ledger/services/backend/`:

```bash
gofmt -l .
go generate ./...
go vet ./...
go vet -tags=integration ./...
go test -race -count=1 ./...
go-arch-lint check
gosec -exclude-generated ./...
CHOREO_TRACE_OUT=/tmp/treasury-trace.json go test -p 1 -race -count=1 -tags=integration ./integration_test/...
```

Verify trace conformance from `ai-factory/iteration-07/treasury-ledger/`:

```bash
choreo verify -spec ./specs -trace /tmp/treasury-trace.json
choreo diff -base ./specs -head /tmp/treasury-trace.json
```
