# `treasury-ledger` — AI Factory Iteration 11

Treasury transfers and double-entry ledger backend built with `eventsalsa v0.0.28` (`choreo v0.0.26`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 11 benchmark protocol.

- **Architecture:** Event-Sourced PostgreSQL 17 with distinct schemas (`transfers`, `ledger`, `infrastructure`), split `cmd/server` + `cmd/worker`, Protobuf `public/` contracts, OpenAPI + `ogen` REST API + raw-body HMAC-SHA256 webhook verification, rotatable envelope encryption (`eventmap-gen -custom`) + compressed/encrypted snapshots, and NATS JetStream relay/subscriber.
- **Wave 1 Grading Verdict:** **`FAIL`** (Wave 2 skipped per benchmark gating rules).
  - **Passed:** Day-0 config, Gate 1 spec freeze, `gofmt`, `go vet`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `govulncheck`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PG integration test, Compose + NATS JetStream + Venom E2E (5/5), and 49/49 black-box probes (auth, HMAC rejection, replay/idempotency, 10x concurrent callbacks, masked responses, DB/broker/log confidentiality).
  - **Blocking Defects:** Gate 2 `choreo/trace` + `choreo verify`/`choreo diff` skipped; Gate 3 clean-room Oracle sessions skipped; `golangci-lint` failed (7 issues); `gosec -exclude-generated` failed (9 `G104` unhandled `Register` errors); corrupt protobuf message retried infinitely instead of routing to `eventsalsa.poison`.
- **Codebase Metrics:** 37 non-generated Go files, 4,257 LOC (2,761 non-test).
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
