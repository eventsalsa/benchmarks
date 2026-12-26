# `treasury-ledger` — AI Factory Iteration 12

Treasury transfers and double-entry ledger backend built with `eventsalsa v0.0.29` (`choreo v0.0.26`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 12 benchmark protocol.

- **Architecture:** Event-Sourced PostgreSQL 17 with distinct schemas (`transfers`, `ledger`, `infrastructure`), split `cmd/server` + `cmd/worker`, Protobuf `public/` contracts (`buf@v1.74.0` + `protoc-gen-go@v1.36.12`), OpenAPI + `ogen` REST API + HMAC-SHA256 webhook verification, rotatable envelope encryption (`eventmap-gen -custom`) + `[gzip, encryptTransformer]` snapshots (`load` + `save`), and NATS JetStream relays/subscribers.
- **Wave 1 Grading Verdict:** **`FAIL`** (Wave 2 skipped per benchmark gating rules).
  - **Passed:** Day-0 config (stable `buf@v1.74.0`), Gate 1 spec freeze, `gofmt`, `go vet`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint`, `gosec -exclude-generated`, `govulncheck`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PG integration test, Compose + NATS JetStream + Venom E2E (`8/8`), auth/HMAC/validation/10x concurrency/canary/snapshot/supervision probes.
  - **Blocking Defects:** Built Gate 2 inline without delegating Builder and skipped `choreo/trace` (`CHOREO_TRACE_OUT`/`choreo verify`/`choreo diff`) & Gate 3 clean-room Oracles; `treasury.poison.v1` inside the same JetStream stream (`TREASURY_EVENTS`) with `TrackMsgID: true` silently dropped poisoned messages via dedup; stray duplicate `services/services/backend/...` `.pb.go` directory.
- **Codebase Metrics:** 67 non-generated Go files, 4,082 LOC.
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
