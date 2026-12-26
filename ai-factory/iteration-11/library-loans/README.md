# `library-loans` — AI Factory Iteration 11

Library lending backend built with `eventsalsa v0.0.28` (`choreo v0.0.26`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 11 benchmark protocol.

- **Architecture:** State-Based PostgreSQL 17 CQRS with 5 bounded contexts (`patrons`, `catalog`, `loans`, `fines`, `audit`) + shared `infrastructure` schema, split `cmd/server` + `cmd/worker`, `watermill-sql/v4` `BYTEA` transactional outbox -> NATS JetStream, and repository-layer envelope encryption + crypto-shredding + HMAC blind index.
- **Wave 1 Grading Verdict:** **`FAIL`** (Wave 2 skipped per benchmark gating rules).
  - **Passed:** Day-0 config, Gate 1 spec freeze, `gofmt`, `go vet`, `go test -race`, `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa check-specs`, `choreo lint -strict`, live PG integration tests (3/3), Compose + NATS JetStream + Venom E2E (9/9), auth, erasure/crypto-shredding, concurrency (10x double-checkout/return, 5-loan cap), and PII confidentiality.
  - **Blocking Defects:** Gate 2 `choreo/trace` + `choreo verify`/`choreo diff` skipped (`eventsalsa check-events` bypassed with `-skip-encryption-parity` due to `[EVENT006]` false positive on raw-`pgx` State-Based `patrons`); Gate 3 clean-room Oracle sessions skipped; `openapi-ogen`/`proto-buf` add-ons pinned (with RC `protobuf v1.37.0-rc.1`) and claimed in `specs/infra.md` but unused; `PoisonQueueWithFilter` filtered only `command.IsRejected(err)` and `worker.go` never read `errCh`.
- **Codebase Metrics:** 58 non-generated Go files, 5,076 LOC.
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
