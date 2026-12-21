# `clinic-queue` (AI Factory Iteration 7)

Event-Sourced modular monolith implementing a clinic reception queue and consultation workflow across two bounded contexts (`reception` and `consultation`), built with `eventsalsa v0.0.14` kit skills, `choreo v0.0.18`, `choreo/trace v0.0.9`, `encryption v0.4.0`, Watermill (`gochannel`), Protobuf (`buf` + `go tool protoc-gen-go`), and `testcontainers-go`.

## Layout

```text
ai-factory/iteration-07/clinic-queue/
├── specs/
│   ├── infra.md                        # Persistence, KMS/keyring, pools, DLQ/retry, runtime config
│   ├── reception/                      # Patient, QueueEntry, patient_directory, queue_board, scenarios
│   ├── consultation/                   # Consultation, FollowUp, consultation_summaries, follow_up_schedule, scenarios
│   └── journeys/                       # Cross-context patient-visit & erasure choreography
├── contracts/
│   ├── buf.yaml
│   ├── buf.gen.yaml
│   └── protos/{reception,consultation}/v1/
└── services/backend/
    ├── go.mod                          # Pins google.golang.org/protobuf/cmd/protoc-gen-go via tool directive
    ├── .go-arch-lint.yml               # v3 dependency boundaries
    ├── cmd/server/main.go
    ├── migrations/                     # 001 infrastructure (+ tombstones), 002 reception, 003 consultation, 004 follow-ups
    ├── scripts/protoc-gen-go           # Delegates to go tool protoc-gen-go
    ├── internal/
    │   ├── shared/                     # Stdlib-only time helpers
    │   ├── component/reception/        # {domain,public,infra}
    │   ├── component/consultation/     # {domain,public,infra}
    │   ├── delivery/http/rest/         # HMAC bearer auth, role authz, public error mapping, protojson
    │   └── bootstrap/                  # Pool, keyring/envelope, buses, consumer daemons, Watermill router
    └── integration_test/               # Flat //go:build integration suite with testcontainers-go PG + CHOREO_TRACE_OUT
```

## Key Architectural Highlights

- **Context-scoped `.choreo` specs:** Actors are declared directly inside `context { ... }` blocks with `dispatches` (no `actors.choreo`, no `public`/`by`/`from` on `command`, no `PublicCommand`/`WithPublicCommands`).
- **Envelope encryption & native tombstones (`encryption v0.4.0`):**
  - `@encrypt(erasable)` PII fields on `Patient`, `QueueEntry` (`by: patient_id`), `Consultation` (`by: patient_id`), and `FollowUp` (`by: patient_id`).
  - `ErasePatient` atomically destroys the `"patient"` DEK via `DestroyKeys` (native tombstone), deletes snapshots, scrubs `patient_directory`, and clears `phone_bidx = NULL`, calling `cachingKeyring.Invalidate()` strictly post-commit.
  - Subsequent writes for erased patients check `GetActiveKey` + `IsDestroyed` to surface `encryption.ErrKeyDestroyed` (`410 Gone`), cleanly distinct from unknown patients (`404 Not Found`).
  - `@encrypt(rotatable)` `billing_ref` on `Consultation` uses version-pinned DEKs with fail-fast decode on `ErrKeyNotFound`; mixed-key snapshots use `snapshot.Codec[T]` wire DTOs.
  - Non-tombstoned reusable cleanup via `DeleteKeys` powers the mutable `reception.kiosk_tokens` lifecycle (`CreateKey` -> `RotateKey` -> `DeleteKeys` -> re-issue).
- **Exact-match blind index:** Canonicalized HMAC-SHA256 `phone_bidx` (dedicated `PHONE_BLIND_INDEX_SECRET`, nullable `UNIQUE`, SQL `NULL` on empty/erased); SQLSTATE `23505` maps to `ErrPhoneAlreadyInUse` (`409 Conflict`).
- **Cross-context Protobuf contracts:** Minimized, PII-free `reception.integration.patient_called.v1` and `reception.integration.patient_erased.v1` relayed over Watermill `gochannel` with DLQ routing (`clinic-queue.dead-letter`) and 5 retries.
- **Test-only tracing:** `eventsalsa.dev/choreo` and `eventsalsa.dev/choreo/trace` are imported strictly in `integration_test/`. Inline projections pass bare `readModel` names to `trace.WrapInlineProjection`, normalized cleanly by `choreo/trace v0.0.9`.

## HTTP API

All endpoints require an HMAC-SHA256 bearer token (`Authorization: Bearer <token>`), returning `401` on missing/invalid tokens and `403` on unauthorized roles.

| Method & Path | Role | Notes |
| :--- | :--- | :--- |
| `POST /v1/patients` | `receptionist` | Register patient (`204`; duplicate -> noop; duplicate phone -> `409`) |
| `PATCH /v1/patients/{patient_id}/contact` | `receptionist` | Update contact phone (`204`; erased -> `410`; unknown -> `404`) |
| `DELETE /v1/patients/{patient_id}` | `privacy_officer` | Erase patient & destroy DEK (`204`; duplicate -> noop) |
| `GET /v1/patients/{patient_id}` | `receptionist` | Protobuf `protojson` view (`200`; zero-redacts PII after erasure) |
| `POST /v1/queue-entries` | `receptionist` | Check in patient (`204`; erased -> `410`; unknown -> `404`) |
| `POST /v1/queue-entries/{entry_id}/call` | `receptionist` | Call next patient & emit `patient_called.v1` (`204`) |
| `POST /v1/queue-entries/{entry_id}/cancel` | `receptionist` | Cancel queue entry (`204`) |
| `POST /v1/queue-entries/{entry_id}/no-show` | `receptionist` | Mark no-show (`204`) |
| `GET /v1/queue-entries` | `receptionist` | Non-PII `protojson` queue board view (`200`) |
| `POST /v1/kiosk-tokens` | `receptionist` | Issue ephemeral kiosk token (`200`, `CreateKey`) |
| `POST /v1/kiosk-tokens/{kiosk_id}/rotate` | `receptionist` | Rotate kiosk token DEK (`200`, `RotateKey`) |
| `GET /v1/kiosk-tokens/{kiosk_id}` | `receptionist` | Read kiosk token view (`200`) |
| `DELETE /v1/kiosk-tokens/{kiosk_id}` | `receptionist` | Revoke kiosk token (`200`, `DeleteKeys`, non-tombstoned) |
| `POST /v1/consultations/{consultation_id}/start` | `clinician` | Start consultation (`204`; redacted -> `410`) |
| `POST /v1/consultations/{consultation_id}/notes` | `clinician` | Record encrypted clinical note (`204`; erased -> `410`) |
| `POST /v1/consultations/{consultation_id}/complete` | `clinician` | Complete consultation (`204`; redacted -> `410`) |
| `GET /v1/consultations/{consultation_id}` | `clinician` | `protojson` view (`200`, `InReadTx`; skips decrypt if redacted) |
| `GET /v1/consultations` | `clinician` | List consultations (`200`, `protojson`, `InReadTx`) |
| `POST /v1/consultation-billing/{consultation_id}/rotate` | `clinician` | Rotate consultation billing DEK (`200`, `RotateKey`) |
| `POST /v1/follow-ups` | `clinician` | Schedule follow-up (`201`; erased -> `410`; unknown -> `404`) |
| `POST /v1/follow-ups/{id}/cancel` | `clinician` | Cancel follow-up (`204`) |
| `GET /v1/follow-ups/{id}` | `clinician` | `protojson` view (`200`, `InReadTx`; zero-redacts after erasure) |

## Verification Commands

Run from `ai-factory/iteration-07/clinic-queue/`:

```bash
gofmt -l services/backend
(cd services/backend && go vet ./... && go vet -tags=integration ./...)
(cd services/backend && go generate ./...)
(cd services/backend && go test -race -count=1 ./...)
(cd services/backend && gosec -exclude-generated ./...)
go-arch-lint check --project-path services/backend
eventsalsa check-specs -dir .
eventsalsa check-events -dir .
choreo lint -strict ./specs
(cd contracts && buf lint)
(cd services/backend && CHOREO_TRACE_OUT=/tmp/clinic-queue.trace.json go test -p 1 -race -count=1 -tags=integration ./integration_test)
choreo verify -spec ./specs -trace /tmp/clinic-queue.trace.json
choreo diff -base ./specs -head /tmp/clinic-queue.trace.json
```
