# `clinic-queue` — AI Factory Iteration 11

Clinic reception and consultation backend built with `eventsalsa v0.0.28` (`choreo v0.0.26`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 11 benchmark protocol.

- **Architecture:** Event-Sourced PostgreSQL 17 with distinct schemas (`reception`, `consultations`, `infrastructure`), unified `cmd/server`, Protobuf `public/` contracts, OpenAPI + `ogen` REST API with role-separated bearer auth, subject-scoped AES-256-GCM envelope encryption + HMAC blind index + cross-context GDPR erasure, and PostgreSQL outbox -> NATS JetStream messaging.
- **Wave 1 Grading Verdict:** **`FAIL`** (Wave 2 skipped per benchmark gating rules).
  - **Passed:** Day-0 config, Gate 1 spec freeze, `gofmt`, `go vet`, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint`, `gosec -exclude-generated`, `govulncheck`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PG integration test, Compose + NATS JetStream + Venom E2E (4/4), RBAC matrix (12/12), GDPR erasure, and PII confidentiality.
  - **Blocking Defects:** Gate 2 `choreo/trace` + `choreo verify`/`choreo diff` skipped; Gate 3 clean-room Oracle sessions skipped; `go generate ./...` failed on off-by-one `buf.gen.yaml` path in `services/backend/internal/component/reception/public/errors.go:3`; all 6 GET endpoints returned HTTP `500` on invalid UUIDs; `snapshot every 5` did not wire `Save`/`Load`.
- **Codebase Metrics:** 87 non-generated Go files, 7,716 LOC.
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
