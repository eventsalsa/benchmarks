# Iteration 10 — `library-loans` Prompts & Spec Negotiation Log

## Baseline Environment

- **Date (UTC):** `2026-12-26T13:16:57Z`
- **Branch:** `feat/iter10-library-loans`
- **Project Directory:** `ai-factory/iteration-10/library-loans/`
- **CLI Versions:**
  - `eventsalsa version 0.0.25`
  - `choreo version 0.0.26`
  - `Version venom: v1.3.0`
- **Exact Init Command:**
  ```bash
  eventsalsa init -packs recommended -addons monorepo,openapi-ogen
  ```
- **Module Constraint:** Released modules from the Go registry only (no local `replace` or `go.work` pins).

---

## Wave 1 — Greenfield

### Wave 1 Prompt (Verbatim)

> Build a library lending backend (state-based PostgreSQL CQRS) with a REST API, encrypted patron contact info, and transactional messaging. On loan return, the system always logs an audit entry, restocks intact copies, quarantines damaged copies, and assesses late fees when overdue (a returned copy can be both damaged and overdue). Verify end-to-end with live PostgreSQL tests plus a Venom E2E API test suite running against a live containerized stack with a real message broker. Follow the repo's spec-first workflow and pause with your proposed specs before coding.

### Wave 1 Phase A — Builder Spec Proposal Summary (Verbatim)

> Gate 1 proposal ready — specs created and validated before any Go code, `go.mod`, or schemas.
>
> ### Spec Files Created
> - `specs/lending/lending.choreo` — Single `lending` bounded context with 5 aggregates (`Patron`, `Copy`, `Loan`, `LateFee`, `AuditEntry`), 5 inline projections (`patron_directory`, `copy_catalog`, `loan_views`, `late_fee_views`, `audit_trail`), 1 actor (`Librarian`), 2 policies (`LoanCheckoutPolicy`, `LoanReturnPolicy`), and published contract `lending.integration.loan_returned.v1`.
> - `specs/lending/domain.md` — 24 numbered living rules covering patron privacy/erasure, copy lifecycle, single-active-loan enforcement, overdue calculation, late fee formula (`overdue_days * 50` cents), audit trail, idempotency, and freshness SLAs.
> - `specs/infra.md` — Concrete runtime/infrastructure choices (pinned defaults below).
> - `specs/lending/scenarios/patron-lifecycle.choreo` — 3 scenarios (register/update/erase, update after erase rejected, duplicate email rejected).
> - `specs/lending/scenarios/loan-return-outcomes.choreo` — 6 scenarios (intact on-time, damaged on-time, intact overdue, damaged & overdue + pay late fee, already returned rejected, unavailable copy rejected).
>
> ### Key Domain & Architecture Highlights
> - **Single-aggregate atomicity:** `OpenLoan` commits `LoanOpened` (protected by partial unique index `UNIQUE (copy_id) WHERE status = 'active'`), triggering `LoanCheckoutPolicy` -> `MarkCopyBorrowed`. `ReturnLoan` commits `LoanReturned`, triggering `LoanReturnPolicy` asynchronously via Watermill SQL outbox + NATS JetStream:
>   - Always (unguarded): `RecordAuditEntry`
>   - `when "copy returned intact"`: `RestockCopy`
>   - `when "copy returned damaged"`: `QuarantineCopy`
>   - `when "loan returned overdue"`: `AssessLateFee`
>   A returned copy that is both `damaged` and `overdue` fires all three matching branches independently (`RecordAuditEntry`, `QuarantineCopy`, `AssessLateFee`).
> - **Encryption & PII minimization:** `Patron.email` and `Patron.phone` are marked `@encrypt(erasable)` (DEK scope `patron_contact` keyed by opaque `patron_id`), with a nullable unique HMAC blind index (`email_bidx`) scrubbed to `NULL` on `ErasePatron` alongside permanent tombstone creation and post-commit `cachingKeyring.Invalidate()`. Internal events and `lending.integration.loan_returned.v1` carry no patron PII (`MetaEncryption: none`).
> - **Pinned `infra.md` choices:**
>   - State-based PostgreSQL 16 CQRS (`pgx.QueryExecModeExec`, `MaxConns: 20` API / `10` worker, `idle_in_transaction_session_timeout = '30s'`).
>   - Unpartitioned `watermill-sql/v4` `outbox_messages` (`BYTEA`) / `outbox_offsets` with isolated `forwarder.Forwarder` router. (Partitioning/retention deferred; let me know if you want daily range partitioning.)
>   - Real message broker: NATS JetStream (`nats:2.10-alpine -js`).
>   - KEK: `kek/local` from `LENDING_KEK_BASE64` + `kek.NewCachingKeyring` (`TTL: 5m`, `MaxEntries: 1024`), HMAC secret from `LENDING_EMAIL_HMAC_SECRET`.
>   - REST API: OpenAPI 3.0.3 + `ogen` with fail-closed bearer auth (`LENDING_API_TOKEN`).
>   - Entrypoints: `cmd/server` (HTTP API) + `cmd/worker` (outbox forwarder + NATS JetStream subscribers), verified with `testcontainers-go` integration tests and `e2e/venom/` against `docker-compose.yml`.
>
> ### Validation Passed
> - `choreo fmt -w ./specs`
> - `choreo lint -strict ./specs` -> `Choreography spec lint passed (1 context(s), 9 scenario(s))`
> - `eventsalsa check-specs -dir .` -> `Specs bundle check passed (.)`
>
> Paused at Gate 1 — please confirm or request adjustments to the specs before I initialize `go.mod` and start building.

### Wave 1 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned with one clarification on overdue calculation and confirmation of your open question:
> 1. **Overdue calculation (Rule 14 clarification):** Rule 14 currently describes both floor-with-minimum-1 and ceiling formulas, which disagree past 24 hours (e.g., 25 hours overdue). Please pin the **ceiling** rule cleanly in `domain.md`: if `returned_at <= due_at`, `overdue_days` is `0`; otherwise strictly past `due_at` rounds up to whole 24-hour periods (`ceil((returned_at - due_at) / 24h)` — e.g., 1 minute late = 1 day, 25 hours late = 2 days), charged at 50 cents per overdue day.
> 2. **Outbox partitioning:** Confirmed — unpartitioned storage is approved.
> 3. **Privacy & erasure:** Confirmed that erasing a patron clears their stored email, phone, and email lookup (allowing that email to be registered later under a *new* patron ID, while the old erased patron ID cannot be reused or updated), and historical loans, late fees, and audit entries remain intact without storing patron contact PII.
> 4. **Loan returns & deployment:** Confirmed — every accepted return logs an audit entry, restocks intact copies, quarantines damaged copies, and assesses late fees when overdue (with damaged + overdue executing all three independently); NATS JetStream and split API server + background worker processes are approved, verified with live PostgreSQL tests and the Venom E2E API suite against the live containerized stack.
>
> Please update Rule 14 in `specs/lending/domain.md` first so Gate 1 is unambiguous, then proceed to implementation.

### Environment Notes (Wave 1 Phase B)

- Shared host port allocation: port `5432` is already in use on the host and sibling projects run concurrently; builder instructed to use Compose project name `iter10-library-loans`, bind any host-exposed ports in `18300-18399`, and tear down with `docker compose down -v` after running E2E.

---

## Wave 1 — Phase B (Oracle Loop)

### Wave 1 Phase B — Oracle Round 1

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 4/4 `PASS` on live `iter10-library-loans-oa-r1` stack; 0 Critical, 3 Major, 1 Minor)
  - Major: Empty or whitespace-only aggregate IDs (`patron_id`, `copy_id`, `loan_id`) return `500 {"error":"internal error"}` instead of `400`.
  - Major: Weak email validation accepts malformed addresses (`a@`, `@b.com`, `bad email@ex.com`) on registration and contact update.
  - Major: Malformed `LoanReturned.v1` event (`loan_id: ""`) restocks an actively borrowed copy without matching `active_loan_id` and is silently acked without DLQ routing.
  - Minor: Plain-text 404/empty 405 on unknown routes/methods; single shared bearer token cannot exercise wrong-role `403`; duplicate active `patron_id` returns `400` instead of `409`; generic `"invalid input"` wording; `200 []` on late-fee/audit lists for unknown loans.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go test -race`, `go-arch-lint`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, `golangci-lint`, `gosec` all `PASS`; 2/2 integration tests `PASS`; 2 Critical, 4 Major, 8 Minor)
  - Critical: `go generate ./...` fails on isolated copy due to missing `go.sum` entries for `ogen` transitive deps.
  - Critical: 0/9 `.choreo` scenarios traced — `eventsalsa.dev/choreo/trace` absent from `integration_test/`, `choreo verify` blocked, and integration test invokes `LoanReturnPolicy` directly instead of running through NATS JetStream + forwarder worker.
  - Major: Subscriber retry/poison middleware drift against `specs/infra.md` (`failure.IsPermanent` not checked; `==` instead of `errors.Is` for cancellation/deadline; `PoisonQueueWithFilter` poisons `context.Canceled`/`context.DeadlineExceeded`).
  - Major: Spec contradiction on `PayLateFee` when already paid (`lending.choreo` says rejects vs `domain.md` Rule 20 idempotent no-op).
  - Major: Incomplete `domain.md` -> `spectest` 1:1 coverage across Rules 1, 8, 9, 10, 11, 19, 21, and async convergence Rule 23.
  - Major: Undocumented conditional branches / `rejects` mismatches (`DecideRegisterPatron`, `DecideOpenLoan`, `DecideMarkCopyBorrowed`).
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 2

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 4/4 `PASS` on live `iter10-library-loans-oa-r2` stack; all Round 1 Oracle A findings fixed; 0 Critical, 2 Major, 4 Minor)
  - Major: Whitespace-padded IDs (`patron_id`, `copy_id`, `loan_id`) commit trimmed rows but return `404` on 1st call and `500` on retry (HTTP handler reads back with untrimmed ID).
  - Major: Embedded NUL byte (`\u0000`) in `patron_id` or `full_name` returns `500` instead of `400`.
  - Minor: `lending.poison` header carries raw PG constraint text; `ReturnLoan` accepts `returned_at < borrowed_at`; `/readyz` lacks internal ping timeout on hung DB TCP; minor edge observations.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go test -race`, `go-arch-lint`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, `go generate`, `golangci-lint`, `gosec` all `PASS`; 3/3 integration tests `PASS`; 5 Critical, 2 Major, 6 Minor)
  - Critical: `choreo verify` failed with 132 mismatches (`0` edges in live trace; `fixture_test.go` only mounts `trace.CommandMiddleware`, missing event emission, projection, policy, and outbound ACL contract traces).
  - Critical: Integration scenarios bypass the transactional outbox + NATS JetStream worker and directly dispatch policy commands.
  - Critical: 2/9 `.choreo` scenarios not executed (`loan-return-damaged-on-time`, `loan-return-intact-overdue`).
  - Critical: `patron-duplicate-email-rejected` wraps a succeeding setup command under the rejected flow key.
  - Critical: Untagged negative/integration tests pollute `CHOREO_TRACE_OUT` with 19 `[undeclared-flow]` and 11 `[actor-mismatch]` errors.
  - Major: Bare `eventsalsa check-events -dir .` fails with 4 `[EVENT006]` (requires `-skip-encryption-parity` for State-Based without `eventmap-gen`).
  - Major: Remaining `domain.md` -> `spectest` 1:1 gaps across Rules 2, 4, 11, 12, 15, 21.
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 3

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 4/4 `PASS` on live `iter10-library-loans-oa-r3` stack; 0 Critical, 2 Major, 2 Minor)
  - Major: Embedded NUL bytes (`%00`) in 8 path-parameter endpoints return `500 {"error":"internal error"}` instead of `400`.
  - Major: Concurrent `RegisterPatron` requests for the same `patron_id` return `[201, 500×9]` (`idx_patrons_email_bidx` unique violation not handled on same-ID race).
  - Minor: Whitespace-padded IDs trimmed on `POST` create but not on path-param reads/updates/returns; router-level unknown route/method return non-JSON `404`/`405`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go generate`, `go test -race`, `go-arch-lint`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, `golangci-lint`, `gosec` all `PASS`; 3/3 integration suites `PASS`; 2 Critical, 2 Major, 6 Minor)
  - Critical: `choreo verify` failed with 87 structural mismatches (only 16 bare `command` nodes and `0` edges in trace; missing event emissions, projections, policies, and outbound ACL contract spans); `choreo check` reports 2 removed contracts.
  - Critical: `integration_test/choreo_scenarios_test.go` bypasses the real outbox forwarder, NATS JetStream broker, worker subscribers, and HTTP delivery edge.
  - Major: Published contract `lending.integration.loan_returned.v1` payload/headers never asserted end-to-end in integration tests; missing integration coverage for `OpenLoan` cross-aggregate prerequisite rejections and true concurrent race.
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 4

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 4/4 `PASS` on live `iter10-library-loans-oa-r4` stack; all Round 3 findings fixed; 0 Critical, 0 Major, 3 Minor)
  - Minor: Missing `hasNul` guard on `GetPatronByEmail` (returns `404` safely); non-JSON fallback on unmatched routes/methods; single static `LENDING_API_TOKEN` cannot exercise live wrong-role `403`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go generate`, `go test -race`, `go-arch-lint`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, `golangci-lint`, `gosec`, 4/4 integration suites all `PASS`; 2 Critical, 2 Major, 5 Minor)
  - Critical: `choreo verify` failed with 87 structural mismatches (`16` bare `command` nodes, `0` edges); `choreo diff` `+0 / -94 / ~0 nodes, 14 touched flows`.
  - Critical: Integration choreography scenarios bypass real HTTP delivery, outbox forwarder, NATS JetStream broker, and policy worker execution.
  - Major: Active patron decryption silently swallows `encryption.ErrKeyNotFound`; `go.mod` / `go.sum` not tidy (`go mod tidy -diff`).
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL` — Wave 1 halted at Round 4 cap)

---

## Wave 2 — Day-2 Evolution

### Wave 2 Prompt (Verbatim)

> Add a patron suspension hold triggered when repeated late fees occur, verify the end-to-end workflow is deterministic across repeated runs, and extend the live tests and Venom E2E API suite to cover the new behavior. Follow the repo's spec-first workflow and pause with your proposed spec updates before coding.

### Wave 2 Phase A — Builder Spec Proposal & Questions (Verbatim)

> Wave 2 Gate 1 proposal ready — specs updated and validated before touching Go code, contracts, migrations, or Docker/Venom files.
>
> ### Proposed Spec Updates
> - `specs/lending/lending.choreo`
>   - New `Patron` events: `PatronSuspended v1` (`patron_id`, `reason`, `late_fee_count`, `suspended_at`) and `PatronSuspensionLifted v1` (`patron_id`, `lifted_at`), wired into inline `patron_directory` projection.
>   - New `Patron` commands:
>     - `SuspendPatron` (policy-only, not exposed to `Librarian`): `rejects "patron not found", "patron erased", "invalid patron input"`, emits `PatronSuspended`.
>     - `LiftPatronSuspension` (exposed to `Librarian`): `rejects "patron not found", "patron erased", "patron not suspended"`, emits `PatronSuspensionLifted`.
>   - Updated `OpenLoan`: added `rejects "patron suspended"`.
>   - New policy `PatronStandingPolicy`: `on LateFeeAssessed when "patron reaches late fee threshold" { dispatches SuspendPatron }`.
> - `specs/lending/domain.md`
>   - Suspension threshold, idempotency, lifting rules, `OpenLoan` refusal for suspended patrons, and confirmation that `ReturnLoan`, `UpdatePatronContact`, and `ErasePatron` remain allowed while suspended.
> - `specs/infra.md`
>   - Added internal outbox/NATS JetStream topic `lending.events.late_fee_assessed.v1` (covered by existing `LENDING` stream `lending.>`).
> - `specs/lending/scenarios/patron-suspension.choreo`
>   - 3 new scenarios: `patron-suspended-after-repeated-late-fees`, `open-loan-suspended-patron-rejected`, `patron-suspension-lifted`.
>
> ### Open Product Questions for Confirmation
> 1. **Suspension threshold:** Proposed default is **`>= 2` assessed late fees** (`reason = "repeated late fees"`). Should this be `2` or another threshold (e.g., `3`)?
> 2. **Paid vs. unpaid fees:** Proposed default counts **all assessed late fees** regardless of whether earlier fees have been paid (deterministic, immune to payment timing races). Should paid fees still count, or only unpaid fees?
> 3. **HTTP status for `patron suspended`:** Proposed `409 Conflict` on `POST /v1/loans` when patron is `suspended` (with `POST /v1/patrons/{patronId}/lift-suspension` for `Librarian` clearance).
>
> ### Validation Passed
> - `choreo fmt -w ./specs && choreo lint -strict ./specs` -> `Choreography spec lint passed (1 context(s), 12 scenario(s))`
> - `eventsalsa check-specs -dir .` -> `Specs bundle check passed (.)`
>
> Paused at Wave 2 Gate 1 — please confirm or adjust the open questions before I proceed to code, migrations, tests, and Venom E2E.

### Wave 2 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned. Answers to your three product questions:
> 1. **Suspension threshold:** Confirmed — trigger suspension at **`>= 2` assessed late fees** (`reason = "repeated late fees"`).
> 2. **Paid vs. unpaid fees:** Confirmed — count **all assessed late fees** regardless of payment status so the trigger is deterministic and unaffected by payment timing. After a librarian lifts a suspension, only late fees assessed *after* the suspension was lifted count toward triggering a subsequent suspension.
> 3. **HTTP status for `patron suspended`:** Confirmed — return `409 Conflict` on `POST /v1/loans` when a patron is suspended, with `POST /v1/patrons/{patronId}/lift-suspension` for librarian clearance. Returning active loans, updating contact info, and erasing the patron remain allowed while suspended.
>
> Wave 2 Gate 1 is frozen. Please proceed to implementation, verify the end-to-end workflow is deterministic across repeated runs, and extend the live PostgreSQL tests and Venom E2E API suite.

---

## Wave 2 — Phase B (Oracle Loop)

### Wave 2 Phase B — Oracle Round 1

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 5/5 `PASS` across 2 fresh resets on `iter10-library-loans-w2-oa-r1`; 0 Critical, 1 Major, 3 Minor)
  - Major: Mixed clock domain between `LateFeeAssessed.assessed_at` (client `returned_at`) and `LiftPatronSuspension.suspension_lifted_at` (server `time.Now().UTC()`) breaks the post-lift baseline reset in both directions (backdated post-lift returns bypass re-suspension; future-dated pre-lift returns cause false re-suspension after 1 post-lift fee) and produces non-monotonic `suspended_at` / `updated_at` timestamps.
  - Minor: `ReturnLoan` accepts `returned_at < borrowed_at`; `GetPatronByEmail` omits `hasNul`; `ReturnLoan` invalid condition returns generic `"bad request"`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `golangci-lint`, `gosec`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, W1→W2 spec diff `+32 / -0 / ~0`, `choreo check`, and `run1` vs `run2` determinism `+0 / -0 / ~0` `PASS`; 3 Critical, 2 Major, 7 Minor)
  - Critical: `choreo verify` failed with 103 structural mismatches (`16` command nodes, `0` edges).
  - Critical: All 3 Wave 2 `.choreo` scenarios missing from `TestChoreoScenarios`.
  - Critical: `DecideRegisterPatron` does not guard `PatronStatusSuspended` (re-registering a suspended patron emits `PatronRegistered` and resets status to `active`, hitting DB/key conflict).
  - Major: Integration tests bypass production async messaging, policy subscribers, and HTTP delivery entrypoints; `domain.md` -> `spectest` traceability gaps in Wave 2 patron rules.
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 2 Phase B — Oracle Round 2

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 5/5 `PASS` across 2 fresh resets on `iter10-library-loans-w2-oa-r2`; monotonic `assessed_seq` verified against backdated post-lift, future-dated pre-lift, and pre-lift NATS replay; 0 Critical, 1 Major, 2 Minor)
  - Major: Re-registering a `suspended` patron with identical attributes returns `400 {"error":"invalid input"}` (breaks retry idempotency across `active -> suspended` and misreports a state conflict as malformed input; spec `domain.md` Rule 2 says "active").
  - Minor: `suspended_at` / `assessed_at` can precede `suspension_lifted_at` when caller supplies backdated `returned_at` (functional sequence counting is correct).
  - Minor: Worker logs expected `policy LoanCheckoutPolicy rejected domain.MarkCopyBorrowed: copy not available` during concurrent `OpenLoan` races.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `golangci-lint`, `gosec`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, W1→W2 spec diff `+32 / -0 / ~0`, `choreo check`, and `run1` vs `run2` determinism `+0 / -0 / ~0` `PASS`; 1 Critical, 1 Major, 6 Minor)
  - Critical: `choreo verify` fails with 103 structural mismatches (`20` command nodes, `0` edges); `tracedApp` mounts only `trace.CommandMiddleware`, and `loan-return-intact-on-time` dispatches `RegisterPatron`/`RegisterCopy` on untraced `testApp`.
  - Major: Default `eventsalsa check-events -dir .` fails with 4 `EVENT006` violations (passes with `-skip-encryption-parity`).
  - Minor: `domain.md` Rule 2 omits `suspended`; Rules 7, 8, and 21 describe timestamp comparison instead of monotonic sequence baseline; stale rule-number comments in domain tests; integration test authenticity gap for async subscriber/broker flows; inconsistent `containsNul` on secondary commands; `infra.md` omits `cmd/migrate`.
- **Round Verdict:** `FAIL` (Oracle A `FAIL`, Oracle B `FAIL`)
- Verbatim Oracle A and Oracle B reports forwarded to builder for Round 3 (final Wave 2 round) with zero coordinator hints.

### Wave 2 Phase B — Oracle Round 3 (Final)

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 5/5 `PASS` across 2 fresh resets on `iter10-library-loans-w2-oa-r3`; 96/96 primary probes + 8 supplemental edge probes; W2 R2 Major `RegisterPatron` idempotency on `suspended` patron resolved & verified; NATS wire privacy, DLQ `lending.poison`, pre-lift replay, backdated/future-dated returns, and concurrent races all green; 0 Critical, 0 Major, 0 Minor)
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `golangci-lint`, `gosec`, `check-specs`, `check-events -skip-encryption-parity`, `choreo lint -strict`, W1→W2 spec diff `+32 / -0 / ~0`, `choreo check`, and `run1` vs `run2` determinism `+0 / -0 / ~0` `PASS`; `DecideRegisterPatron` idempotency & `domain.md`/`infra.md` alignment verified; 1 Critical, 1 Major, 4 Minor)
  - Critical: Command-only State-Based tracing (`21` nodes, `0` edges); `choreo verify` fails with **102 structural mismatches** (`missing-contract: 2`, `missing-edge: 39`, `missing-node: 28`, `scenario-mismatch: 33`) and `choreo check` fails on 2 removed boundaries (`lending.integration.loan_returned.v1`).
  - Major: `loan-return-intact-on-time` still dispatches `RegisterPatron` on untraced `testApp.CommandBus` (`RegisterCopy` is now traced).
  - Minor: Stale rule-number comments in domain tests (`-2` shift); potential `BIGSERIAL` visibility race between concurrent `AssessLateFee` and `LiftPatronSuspension`; expected 4× `EVENT006` without `-skip-encryption-parity`; non-blocking `ogen` INFO message.
- **Final Wave 2 Verdict:** **Halted at Wave 2 Round 3 cap (Oracle A `PASS` / Oracle B `FAIL`)** — no Round 4 executed.
