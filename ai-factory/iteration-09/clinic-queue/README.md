# Clinic Queue — AI Factory Iteration 09

Two-context clinic reception and consultation backend built with [eventsalsa](https://eventsalsa.dev), PostgreSQL 16+, OpenAPI (`ogen`), Protobuf (`buf`), and Watermill via the unbiased AI Factory benchmark protocol (see [PROMPTS.md](PROMPTS.md)).

## Bounded Contexts

- **Reception (`services/backend/internal/component/reception`)**
  - Aggregates: `Patient`, `QueueEntry`, `KioskCredential`
  - Workflows: register patients, GDPR erasure, check-in (staff & location-scoped kiosk ACL), call with urgency priority (`routine`, `urgent`, `emergency`), cancel, mark no-show, issue/rotate kiosk credentials (HMAC-SHA256 hash only; raw secret returned once at HTTP edge)
  - Event evolution: `PatientCalled` preserved at `v1` and evolved to `v2` with explicit `v1 -> v2` upcaster (`routine` default) in both full and redacted codecs (`eventmap-gen -upcast PatientCalled.v1->v2`)
  - Published contracts (Protobuf): `reception.integration.patient_registered.v1` (patient PII wrapped in stateless `SealedPayload`) and `reception.integration.patient_erased.v1`
- **Consultation (`services/backend/internal/component/consultation`)**
  - Aggregates: `ConsultationPatient`, `Consultation`, `FollowUp`
  - Workflows: sync patient profile from reception contract, handle GDPR erasure (including out-of-order erasure tombstones and same-tx cleanup of summaries and follow-ups), record consultations, schedule follow-ups (guarded with `FOR UPDATE` so missing/erased patients cannot be recreated)
  - Durable poison storage (`consultation.poison_messages`) with `-list-poison` / `-replay-poison` operator CLI modes

## Verification Snapshot

| Wave | `choreo verify` | `choreo diff` | Oracle Rounds |
| --- | --- | --- | --- |
| Wave 1 (Greenfield) | Passed (2 contexts, 83 trace nodes) | `+0 / -0 / ~0` | R1 `FAIL` → R2 `FAIL` → R3 `FAIL` → R4 `FAIL` → R5 `PASS` |
| Wave 2 (Evolution) | Passed (2 contexts, 92 trace nodes) | `+0 / -0 / ~0` | R1 `PASS` |

## Gates Passing (Wave 2)

- `gofmt -l services/backend`
- `go vet ./...` and `go vet -tags=integration ./...`
- `go test -race -count=1 ./...`
- `go-arch-lint check --project-path services/backend`
- `buf lint`
- `eventsalsa check-specs -dir . -level strict` and `eventsalsa check-events -dir .`
- `choreo lint -strict ./specs` (2 contexts, 28 scenarios)
- `go test -tags=integration -c -o /dev/null ./integration_test`
- Live PostgreSQL integration suite (`ok clinicqueue.dev/backend/integration_test`)
- `choreo verify -spec ./specs` (92 trace nodes) and `choreo diff` (`+0 / -0 / ~0`)

## Baseline Versions

- `eventsalsa version 0.0.20`
- `choreo version 0.0.23`
- Init command: `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
