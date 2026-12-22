# library-loans (Iteration 8)

State-Based PostgreSQL CQRS service implementing the `lending` bounded context with:

- **Watermill SQL transactional outbox** (`watermill-sql/v4` + `watermill/components/forwarder`) over unpartitioned `BYTEA` `outbox_messages` and `outbox_offsets` tables
- **Whole-payload `entity`-scoped outbox encryption** (`eventsalsa.dev/encryption/postgres` + `eventsalsa.dev/cqrs/messaging.BuildAAD`) with `encryption.ErrKeyDestroyed` ack-and-skip handling
- **Per-handler Watermill middleware pipeline:** `PoisonQueueWithFilter -> Retry -> Recoverer -> Decrypt -> Handler` (`msg.Copy()` before replacing `Payload`, `handler.AddMiddleware` so the forwarder internal handler is unaffected)
- **Contract-first OpenAPI + `ogen` HTTP delivery** (`openapi-ogen` add-on) with bearer-token edge authentication (`401`/`403` enforced before `command.Bus`)
- **Protobuf integration event contracts** (`buf` + module-pinned `go tool protoc-gen-go`)
- **Runnable unified entrypoint** (`cmd/server`) starting and gracefully shutting down the HTTP server, Watermill `forwarder`, and `Router`
- **Day-2 reservation queue & patron late-fee summary read model** (Wave 2 additive migration `00002_reservations_and_fee_summary.sql`)
- **Test-only `eventsalsa.dev/choreo/trace v0.0.10` instrumentation** (`trace.NewTxBuffer` + `trace.WithEventStepID`) strictly inside `integration_test/`

## Layout

```text
ai-factory/iteration-08/library-loans/
├── specs/lending/                  # Context-scoped .choreo specs, domain.md (rules 1–37), infra.md, 10 scenarios
├── contracts/
│   ├── buf.yaml / buf.gen.yaml     # Protobuf lint & generation config
│   ├── protos/lending/v1/          # Integration event schemas
│   └── openapi/lending/v1/         # OpenAPI 3.x contract for ogen HTTP delivery
└── services/backend/
    ├── .go-arch-lint.yml           # v3 Clean Architecture boundary rules
    ├── go.mod / go.sum             # Tool-pinned ogen & protoc-gen-go
    ├── migrations/                 # 00001_init.sql & 00002_reservations_and_fee_summary.sql
    ├── cmd/server/                 # Runnable server + Watermill forwarder/router lifecycle
    ├── internal/
    │   ├── bootstrap/              # Config, pool, buses, messaging, module wiring, App lifecycle
    │   ├── component/lending/
    │   │   ├── domain/             # Pure aggregates (Copy, LateFee), decisions, policy, events/v1, spectest
    │   │   ├── public/             # Versioned commands, queries, sentinel errors, generated *.pb.go
    │   │   └── infra/              # persistence, cqrs, projections, reactors, messaging, subscribers
    │   └── delivery/http/          # ogen generated api/ + thin resource handlers, auth & error mappers
    └── integration_test/           # Flat testcontainers-go PG suite + choreo/trace instrumentation
```

## HTTP API

All endpoints require `Authorization: Bearer <token>`.

| Method & Path | Operation | Role | Description |
| :--- | :--- | :--- | :--- |
| `POST /v1/copies` | `RegisterCopy` | `librarian` | Register a library copy (idempotent on identical attributes) |
| `GET /v1/copies` | `ListCatalog` | `librarian` \| `patron` | List catalog entries |
| `GET /v1/copies/{copyId}` | `GetCatalogEntry` | `librarian` \| `patron` | Fetch a single catalog entry |
| `POST /v1/copies/{copyId}/checkouts` | `CheckoutCopy` | `patron` | Check out an available copy or claim own ready reservation |
| `POST /v1/copies/{copyId}/returns` | `ReturnCopy` | `patron` | Return a checked-out copy (on-time vs late fee, promotes head reservation if queued) |
| `POST /v1/copies/{copyId}/reservations` | `ReserveCopy` | `patron` | Queue a reservation for a checked-out or reserved copy |
| `DELETE /v1/copies/{copyId}/reservations/{reservationId}` | `CancelReservation` | `patron` | Cancel an active queued or ready reservation |
| `GET /v1/copies/{copyId}/reservations` | `ListReservations` | `librarian` \| `patron` | List reservation queue entries for a copy |
| `GET /v1/late-fees` | `ListLateFees` | `librarian` \| `patron` | List assessed late fees |
| `GET /v1/late-fees/{feeId}` | `GetLateFee` | `librarian` \| `patron` | Fetch a single late fee |
| `GET /v1/patrons/{patronId}/late-fee-summary` | `GetPatronLateFeeSummary` | `librarian` \| `patron` | Read aggregate late-fee summary for a patron |

## Environment Variables (`cmd/server`)

- `LENDING_HTTP_ADDR` (default `:8080`)
- `LENDING_DATABASE_URL` (PostgreSQL DSN)
- `LENDING_DB_MAX_CONNS` (default `10`)
- `LENDING_KEK_BASE64` (base64-encoded 32-byte AES-256 KEK for `lending-outbox-v1`)
- `LENDING_LIBRARIAN_TOKEN` / `LENDING_PATRON_TOKENS` (opaque bearer tokens mapped to roles & subjects)

## Verification Commands

From `ai-factory/iteration-08/library-loans`:

```bash
gofmt -l .
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
choreo lint -strict ./specs
(cd contracts && buf lint)
(cd services/backend && go generate ./... && go vet ./... && go vet -tags=integration ./...)
(cd services/backend && go test -race -count=1 ./...)
(cd services/backend && go-arch-lint check)
```

Live PostgreSQL integration tests and choreography trace parity (requires Docker):

```bash
cd services/backend
CHOREO_TRACE_OUT=/tmp/iter8-run1.json go test -p 1 -race -count=1 -tags=integration ./integration_test/...
CHOREO_TRACE_OUT=/tmp/iter8-run2.json go test -p 1 -race -count=1 -tags=integration ./integration_test/...
cd ../..
choreo verify -spec ./specs -trace /tmp/iter8-run1.json
choreo diff -base ./specs -head /tmp/iter8-run1.json
choreo diff -base /tmp/iter8-run1.json -head /tmp/iter8-run2.json
```
