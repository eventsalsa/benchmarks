# Library Loans (`iteration-07`)

Pure State-Based PostgreSQL CQRS modular monolith with a Watermill SQL transactional outbox (`watermill-sql/v4`), Protobuf contracts (`buf` + module-pinned `go tool protoc-gen-go`), HMAC-SHA256 authenticated HTTP delivery, and test-only `eventsalsa.dev/choreo/trace` verification.

## Layout

```text
specs/lending/                      # Context-scoped .choreo specs, living domain.md, infra.md, and scenarios
contracts/protos/                   # buf.yaml, buf.gen.yaml, lending.events.v1 & lending.queries.v1 protos
services/backend/
├── .go-arch-lint.yml               # v3 architecture boundary rules (strict vendor deny)
├── cmd/server/                     # Runtime entrypoint
├── migrations/                     # Embedded PostgreSQL schema (copies, patron_accounts, reservation_queues, read models, outbox)
├── integration_test/               # Flat //go:build integration testcontainers-go suite + choreo/trace wiring
└── internal/
    ├── bootstrap/                  # Composition root (pools, command/query buses, messaging router, app)
    ├── delivery/http/              # REST JSON HTTP handlers, HMAC-SHA256 bearer auth, error mapping
    └── component/lending/
        ├── domain/                 # Pure stdlib aggregates, deciders, policies, sentinels, events/v1, 1:1 spectest suites
        ├── public/                 # Versioned commands/v1, queries/v1 (*.pb.go), events/v1 (*.pb.go + topics), stdlib errors
        └── infra/
            ├── cqrs/               # Single-tx adapters, read-only query handlers, error classifier
            ├── messaging/          # Single-table watermill_outbox, QueryExecModeExec JSON adapter, forwarder, router/DLQ
            ├── persistence/        # StateRepository[S] with WHERE version = $N OCC, OutboxWriter port, ready-hold lookup
            ├── projections/        # Inline copy_catalog & reservation_queue upserts, async patron_late_fees ledger queries
            └── subscribers/        # Watermill policy & async projection handlers
```

## HTTP API

All routes require `Authorization: Bearer <token>` signed with HMAC-SHA256 carrying `sub` (UUID) and `role` (`librarian` or `patron`). Missing or invalid tokens return `401`; unauthorized roles return `403`.

| Method | Path | Role | Purpose |
| :--- | :--- | :--- | :--- |
| `POST` | `/v1/copies` | `librarian` | Register a library copy (`RegisterCopy`) |
| `GET` | `/v1/copies/{copyID}` | `librarian`, `patron` | Read inline `copy_catalog` entry (`protojson`) |
| `POST` | `/v1/copies/{copyID}/checkout` | `patron` | Checkout a copy, optionally claiming a ready `reservation_id` (`CheckoutCopy`) |
| `POST` | `/v1/copies/{copyID}/return` | `patron` | Return a copy; late returns emit `LateReturnRecorded` (`ReturnCopy`) |
| `GET` | `/v1/patrons/{patronID}/late-fees` | `librarian`, matching `patron` | Read async `patron_late_fees` summary & entries (`protojson`) |
| `POST` | `/v1/copies/{copyID}/reservations` | `patron` | Place a FIFO reservation (`ReserveCopy`) |
| `DELETE` | `/v1/copies/{copyID}/reservations/{reservationID}` | `patron` | Cancel a reservation (`CancelReservation`) |
| `GET` | `/v1/copies/{copyID}/reservations` | `librarian`, `patron` | Read inline `reservation_queue` view (`protojson`) |

## Verification Commands

From `services/backend/`:

```bash
gofmt -l .
go generate ./...
go vet ./...
go vet -tags=integration ./...
go test -race -count=1 ./...
go-arch-lint check
CHOREO_TRACE_OUT=/tmp/iter7-run1.json go test -p 1 -race -count=1 -tags=integration ./...
CHOREO_TRACE_OUT=/tmp/iter7-run2.json go test -p 1 -race -count=1 -tags=integration ./...
```

From `contracts/protos/`:

```bash
buf lint
```

From `ai-factory/iteration-07/library-loans/`:

```bash
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
choreo lint -strict ./specs
choreo verify -spec ./specs -trace /tmp/iter7-run1.json
choreo diff -base ./specs -head /tmp/iter7-run1.json
choreo diff -base /tmp/iter7-run1.json -head /tmp/iter7-run2.json
```
