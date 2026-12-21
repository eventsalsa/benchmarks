# library-loans

Pure State-Based PostgreSQL CQRS service for library copy loans, with a transactional SQL outbox and Watermill projections.

## Layout

- `specs/`: frozen choreography specification, domain rules, infrastructure overrides, and scenarios.
- `contracts/protos/`: Protobuf definitions for integration events and query DTOs, with `buf` configuration.
- `services/backend/`: Go module `eventsalsa.dev/benchmarks/library-loans/services/backend`.
  - `internal/component/lending/domain/`: pure aggregate decider, rules, sentinel errors, and domain events.
  - `internal/component/lending/public/`: public commands, queries, errors, and generated Protobuf event/query contracts.
  - `internal/component/lending/infra/`: PostgreSQL persistence, CQRS adapters, Watermill messaging, projection stores, and subscribers.
  - `internal/delivery/http/`: HTTP delivery, edge authentication, and error mapping.
  - `internal/bootstrap/`: composition root and dependency wiring.
  - `migrations/`: embedded SQL schema for the `lending` schema and Watermill outbox/offset tables.
  - `integration_test/`: testcontainers-backed integration suite gated by the `integration` build tag.
  - `cmd/server/`: server entrypoint.
- `.go-arch-lint.yml`: architecture boundary rules for the backend module.

## Commands

Run checks from the repository root unless noted otherwise:

```bash
go-arch-lint check --project-path services/backend
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
choreo lint -strict ./specs
```

Run Go checks from `services/backend`:

```bash
go generate ./...
gofmt -l .
go vet ./...
go test -race -count=1 ./...
CHOREO_TRACE_OUT=/tmp/i6-wave1-trace.json go test -p 1 -race -count=1 -tags=integration ./integration_test/...
```

Code generation requires `buf` on `PATH`. `protoc-gen-go` is pinned through the module `tool` directive in `services/backend/go.mod` and invoked by `buf` as `go tool protoc-gen-go`; a system `protoc` binary is not required.

Integration tests start PostgreSQL with `testcontainers-go`. Set `TEST_DATABASE_URL` to run them against an existing PostgreSQL database instead.

Verify the captured trace from the repository root:

```bash
choreo verify -spec ./specs -trace /tmp/i6-wave1-trace.json
choreo diff -base ./specs -head /tmp/i6-wave1-trace.json
```

## HTTP API

All endpoints require `Authorization: Bearer <token>` and `X-Actor-Role: librarian|patron` with `X-Actor-ID`. The development token defaults to `dev-token` and is configured with `LENDING_AUTH_TOKEN`.

- `POST /v1/copies` (librarian): register a copy.
- `POST /v1/copies/{copyID}/checkout` (patron): check out an available copy or a reservation ready for that patron.
- `POST /v1/copies/{copyID}/return` (patron): return an active loan.
- `POST /v1/copies/{copyID}/reservations` (patron): reserve a copy for pickup.
- `DELETE /v1/copies/{copyID}/reservations/{reservationID}` (patron): cancel a reservation.
- `GET /v1/copies`, `GET /v1/copies/{copyID}`: read the catalog projection.
- `GET /v1/late-fees`, `GET /v1/late-fees/{loanID}`: read assessed late fees.
- `GET /v1/reservations`, `GET /v1/reservations/{reservationID}`: read the reservation projection.
