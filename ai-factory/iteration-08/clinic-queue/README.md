# Clinic Queue (Iteration 8)

Event-Sourced Go modular monolith for clinic patient reception, queue dispatch, and consultation notes, built with the `eventsalsa` kit (`v0.0.17`), `choreo` (`v0.0.19`), `encryption` (`v0.5.0`), `consumer` (`v0.9.1`), `cqrs` (`v0.0.5`), `snapshot` (`v0.0.5`), Watermill, Protobuf (`buf`), and contract-first OpenAPI + `ogen`.

## Architecture & Layout

```text
ai-factory/iteration-08/clinic-queue/
├── contracts/
│   ├── openapi/openapi.yaml         # Contract-first REST API specification (ogen)
│   └── proto/                       # Versioned cross-BC Protobuf contracts (buf)
│       └── clinic/reception/v1/     # PatientCalledV1 (+ SealedPayload), PatientErasedV1
├── specs/
│   ├── infra.md                     # Global deployment, DB, KEK, and outbox topology
│   ├── journeys/patient-flow.choreo # End-to-end patient journey
│   ├── reception/                   # Context-scoped .choreo, domain.md, infra.md, scenarios
│   └── consultation/                # Context-scoped .choreo, domain.md, infra.md, scenarios
└── services/backend/
    ├── .go-arch-lint.yml            # v3 Clean Architecture & BC boundary enforcement
    ├── cmd/server/main.go           # Unified HTTP + Watermill router + consumer.Daemon entrypoint
    ├── migrations/                  # Incremental SQL migrations (incl. encryption tombstones)
    ├── internal/
    │   ├── bootstrap/               # Composition root (pools, crypto, buses, messaging, HTTP)
    │   ├── delivery/http/           # Thin ogen handlers, SecurityHandler auth, error mapping
    │   │   └── ogenapi/             # Generated ogen server/client code (--clean target)
    │   └── component/
    │       ├── reception/           # Patient, QueueEntry, KioskToken aggregates & ACL relays
    │       └── consultation/        # Consultation, FollowUp aggregates & Inbound ACL subscribers
    └── integration_test/            # Live PostgreSQL testcontainers-go suite + CHOREO_TRACE_OUT
```

## Key Patterns

- **Subject-scoped crypto-shredding & tombstones (`encryption v0.5.0`):**
  - `reception` creates subject DEKs via `CreateKey` on `RegisterPatient`, shreds them via `DestroyKeys` on `ErasePatient` (native `*_tombstones` table + snapshot deletion + blind-index scrubbing + post-commit `cachingKeyring.Invalidate()`), and rejects post-erasure writes with `encryption.ErrKeyDestroyed` (`410 Gone`).
  - `consultation` maintains its own `consultation_patient` erasable scope and handles `PatientErasedV1` fan-out via `ErasePatientRecords`, deleting `consultation` and `follow_up` snapshots and scrubbing read models atomically.
  - Reusable operational keys (`kiosk_token`) use `@encrypt(rotatable)` with `DeleteKeys` (no tombstone), allowing clean re-provisioning via `CreateKey`.
- **Direct lifecycle transactions (`#281`):** Write handlers use explicit single `cqrspostgres.InTx` with `LoadTx` / `AppendTx` and exported `keyStore.IsDestroyed` (no generic hook wrappers, no raw tombstone SQL).
- **Stateless encryption in transit (`SealedPayload`, `#206`):** `PatientCalledV1` groups sensitive fields inside a `SealedPayload` Proto sub-message (`algorithm`, `kek_id`, `wrapped_dek`, `ciphertext` — omitting `nonce` and `aad`), sealed/opened with `envelope.Seal`/`Open` under a scoped rotatable transit KEK, independently recomputed topic-independent AAD (`messaging.BuildAAD`), explicit receiver `algorithm` allowlist (`aes-256-gcm`), and outer Watermill `MetaEncryption: none`.
- **Cross-BC `CHOREO105` remediation:** Integration contracts never carry `@encrypt(erasable)` directly; `PatientCalledV1` uses opaque `SealedPayload` and erasure coordinates asynchronously via `PatientErasedV1` fan-out (eventual-consistency window documented in `specs/*/domain.md`).
- **OpenAPI + `ogen` HTTP delivery (`#283`):** Contract-first handlers split by resource (`patient_handlers.go`, `queue_handlers.go`, `kiosk_handlers.go`, `consultation_handlers.go`, `follow_up_handlers.go`), delegating strictly through `command.Bus` and `query.Execute[R]`. Fail-closed `SecurityHandler` role checks run against constant-time SHA-256 token digests before command dispatch.
- **Wave 2 (`follow_up` secondary aggregate):** Added `FollowUp` aggregate (`ScheduleFollowUp` / `GetFollowUp`, incremental migration `0011_follow_ups.sql`) referencing `patient_id` via `GetActiveKey` only (no `CreateKey` fallback), returning `404` when a non-erased patient lacks a key and `410` (`ErrKeyDestroyed`) after erasure.

## REST API

All endpoints require Bearer authentication (`Authorization: Bearer <token>`) mapped to roles (`receptionist`, `clinician`, `admin`).

| Method | Path | Roles | Purpose |
| :--- | :--- | :--- | :--- |
| `POST` | `/patients` | `receptionist`, `admin` | Register a patient (creates erasable DEK) |
| `GET` | `/patients/{patientId}` | `receptionist`, `clinician`, `admin` | Read patient summary (redacts after erasure) |
| `PATCH` | `/patients/{patientId}/contact` | `receptionist`, `admin` | Update patient contact info |
| `DELETE` | `/patients/{patientId}` | `admin` | Erase patient PII (tombstone + fan-out) |
| `POST` | `/queue-entries/{queueEntryId}/check-in` | `receptionist`, `admin` | Check patient into queue |
| `POST` | `/queue-entries/{queueEntryId}/call` | `receptionist`, `admin` | Call patient (publishes `PatientCalledV1`) |
| `POST` | `/queue-entries/{queueEntryId}/cancel` | `receptionist`, `admin` | Cancel check-in |
| `POST` | `/queue-entries/{queueEntryId}/no-show` | `receptionist`, `admin` | Mark patient no-show |
| `GET` | `/queue` | `receptionist`, `clinician`, `admin` | List queue entries |
| `POST` | `/kiosk-tokens/{kioskId}` | `admin` | Issue rotatable kiosk token |
| `POST` | `/kiosk-tokens/{kioskId}/rotate` | `admin` | Rotate kiosk token DEK |
| `DELETE` | `/kiosk-tokens/{kioskId}` | `admin` | Purge kiosk token (`DeleteKeys`, re-provisionable) |
| `POST` | `/consultations` | `clinician`, `admin` | Start consultation |
| `POST` | `/consultations/{consultationId}/notes` | `clinician`, `admin` | Record encrypted clinical note |
| `POST` | `/consultations/{consultationId}/complete` | `clinician`, `admin` | Complete consultation |
| `GET` | `/consultations/{consultationId}` | `clinician`, `admin` | Read consultation summary and notes |
| `DELETE` | `/consultations/patients/{patientId}/records` | `admin` | Erase consultation-side patient records |
| `POST` | `/follow-ups` | `clinician`, `admin` | Schedule follow-up (`GetActiveKey` only) |
| `GET` | `/follow-ups/{followUpId}` | `clinician`, `admin` | Read follow-up (redacts after erasure) |

Error responses map centrally to `400`, `401`, `403`, `404`, `409`, `410` (`ErrKeyDestroyed` / erased patient), and `500`.

## Verification Commands

Run from `ai-factory/iteration-08/clinic-queue/`:

```bash
# Specs, event schemas, and Protobuf contracts
eventsalsa check-specs -dir . -level strict
eventsalsa check-events -dir .
choreo lint -strict ./specs
(cd contracts/proto && buf lint)

# Backend formatting, generation, lint, unit tests, and build
cd services/backend
gofmt -l .
go generate ./...
go vet ./...
go vet -tags=integration ./...
go test -race -count=1 ./...
go-arch-lint check
go build ./cmd/server

# Live PostgreSQL integration suite + choreography trace verification
CHOREO_TRACE_OUT=/tmp/clinic-queue-trace.json go test -tags=integration -race -count=1 ./integration_test/...
cd ../..
choreo verify -spec ./specs -trace /tmp/clinic-queue-trace.json
choreo diff -base ./specs -head /tmp/clinic-queue-trace.json
```
