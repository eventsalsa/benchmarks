# Iteration 9 — `library-loans` Prompts & Q&A Archive

- **Date:** 2026-12-23
- **`eventsalsa version`:** `0.0.20`
- **`choreo version`:** `0.0.23`
- **Init command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **Builder model:** `deepseek-flash` via `grok-bridge` (`reasoning_effort: high`)

---

## Wave 1 — Greenfield

### Wave 1 Prompt (Verbatim)

> Build a library lending backend (state-based PostgreSQL CQRS) with a REST API, encrypted patron contact info, and transactional messaging. On loan return, the system always logs an audit entry, restocks intact copies, quarantines damaged copies, and assesses late fees when overdue (a returned copy can be both damaged and overdue). Verify with live PostgreSQL tests and pause with your proposed specs before coding.

### Wave 1 Phase A — Builder Spec Proposal Summary (Verbatim)

> The proposed specification bundle is ready and I have paused before creating any Go module, contract files, migrations, or application code.
>
> ## Proposed spec bundle
>
> - `specs/lending/lending.choreo` — bounded context `lending` with aggregates `Patron`, `Copy`, `Loan`, `LateFee`, and `AuditEntry`
> - `specs/lending/domain.md` — 37 numbered business rules covering patrons, encrypted contact data, copy status, loans, overdue calculation, late fee cap, return audit, and idempotency
> - `specs/lending/infra.md` — State-Based PostgreSQL CQRS, PostgreSQL schema and reservation table, encryption/DEK lifecycle and blind index, Watermill SQL outbox and router, Protobuf contracts, OpenAPI/ogen REST API, auth, pools, and live PostgreSQL test profile
> - `specs/lending/scenarios/patrons.choreo`, `specs/lending/scenarios/loans.choreo`, `specs/lending/scenarios/returns.choreo` — 14 scenarios
>
> ## Key proposed behavior
>
> - `ReturnLoan` emits `LoanReturned` after atomically updating the loan and releasing the active-copy reservation.
> - `ReturnAuditPolicy` unconditionally dispatches `RecordReturnAudit`.
> - `CopyDispositionPolicy` dispatches `RestockCopy` for intact returns and `QuarantineCopy` for damaged returns.
> - `LateFeePolicy` dispatches `AssessLateFee` when `overdue_days > 0`; the scenario `loan-return-damaged-overdue` exercises quarantining, late-fee assessment, and audit recording together.
> - Late fee formula: `overdue_days = ceil((returned_at - due_at) / 24h)` when overdue, with `late_fee_cents = min(overdue_days * 50, 2000)`.
> - Patron `email` and `phone` are marked `@encrypt(erasable)`; `infra.md` pins erasable DEKs, key tombstone erasure, post-erasure redaction, and an HMAC blind index for exact-match email lookup.
> - Transactional messaging uses Watermill's `outbox_messages`/`outbox_offsets` schema with `BYTEA` payloads, a forwarder, policy router, poison queue, and published Protobuf contracts `lending.integration.loan_returned.v1` and `lending.integration.late_fee_assessed.v1`. Patron contact data is omitted from outbox payloads and contracts.
>
> ## Validation completed
>
> The spec bundle passes:
>
> - `choreo fmt -check ./specs`
> - `choreo lint -strict ./specs` — 1 context, 14 scenarios
> - `eventsalsa check-specs -dir . -level strict`
>
> The live PostgreSQL test suite will be implemented and run after you approve these specs.

### Wave 1 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned as proposed, with these product confirmations:
> - Late fee rule is confirmed: strictly past `due_at` is overdue, ceiling of elapsed 24-hour periods, 50 cents per overdue day capped at 2,000 cents, applied identically to intact and damaged copies.
> - Privacy and erasure are confirmed: erasing patron contact info removes their email/phone and email lookupability and rejects future contact updates, while keeping existing loan, late-fee, and return-audit history intact with no patron `full_name`, `email`, or `phone` in audit entries, outbox rows, or published integration contracts.
> - A patron whose contact info has been erased may still hold historical records and remain identifiable by `patron_id`.
> - Return processing guarantees are confirmed: every accepted return logs an audit entry, restocks intact copies, quarantines damaged copies, and assesses late fees whenever overdue (including when a returned copy is both damaged and overdue).
> - Deployment and verification expectations are confirmed: single server binary supporting API and worker modes, authenticated REST API with read/write scopes, graceful shutdown, and live PostgreSQL integration verification.
>
> The specs are now pinned. Proceed to implementation.

### Wave 1 Phase B — Oracle Loop Summary

- **Round 1 Oracle** (`88a0b1a4-2d90-4a2e-8f6c-5aed29d25118`): `FAIL` (1 BLOCKER: missing `eventmap-gen -custom` codecs; 4 MEDIUM: `subscribers/` vs `reactors/`, spec rot `ErrCopyNotFound`/`ErrLoanAlreadyExists`, file-cohesion stacking, traceability gaps; 7 LOW). Verbatim report passed back to builder with zero coordinator hints.
- **Round 2 Oracle** (`ad2265d1-310d-4718-8363-0d922843e518`): `FAIL` (1 BLOCKER: `event_mapping.gen.go` imported bare `"uuid"` + `uuid.Nil()`; 1 HIGH: event structs stacked in `domain/events/v1/`; 1 MEDIUM: checkout precheck ordering masked `ErrLoanAlreadyExists`; 1 LOW: `public/queries/v1/patron.go` stacking). Verbatim report passed back to builder with zero coordinator hints.
- **Round 3 Oracle** (`04d95f41-1a36-446a-86c3-3e116f2c3bb7`): `FAIL` (1 HIGH: `gosec` G304/G306 on `eventmapgenfix/main.go`; 3 MEDIUM: `isValidPhone` rule-2 mismatch, write-path decryption of patron contact, `loan_test.go` missing rule 17–18 spectests; 3 LOW: stale copy command `LoanID` check, unused `eventsalsa.dev/store` import from `eventmap-gen`, `buf` vs `go tool` drift). Verbatim report passed back to builder with zero coordinator hints.
- **Round 4 Oracle** (`0985edb8-4ef4-495f-903f-364e9fc0c195`): **`PASS`** (0 BLOCKER, 0 HIGH, 0 MEDIUM, 4 LOW).
- **Host-side Wave 1 verification:** `eventsalsa check-events -dir .` passed, `eventsalsa check-specs -dir . -level strict` passed, `choreo lint -strict ./specs` passed (1 context, 14 scenarios), `go vet ./...` passed, `go test -race -count=1 ./...` passed, `testcontainers-go` PostgreSQL 16 `integration_test` passed (`8.759s`), `choreo verify` passed (1 context, 68 trace nodes), `choreo diff -base ./specs -head <trace>` = `+0 / -0 / ~0 nodes, 0 touched flows`.

---

## Wave 2 — Day-2 Evolution

### Wave 2 Prompt (Verbatim)

> Add a patron suspension hold triggered when repeated late fees occur, and verify the end-to-end workflow is deterministic across repeated runs.

### Wave 2 Phase A — Builder Spec Proposal & Questions (Verbatim)

> ## Proposed specification changes
>
> Extend the existing `Patron` aggregate with `suspended` (`bool`) and `suspended_at` (`timestamp`), add `PatronSuspended`, `PatronSuspensionCleared`, `SuspendPatron`, `ClearPatronSuspension`, and `PatronSuspensionPolicy` on `LateFeeAssessed`. Add `ErrPatronSuspended` on `CheckOutLoan`. Add `specs/lending/scenarios/suspension.choreo` with 4 scenarios (`patron-suspension-triggered-by-repeated-late-fees`, `loan-checkout-rejected-when-patron-suspended`, `patron-suspension-cleared`, `loan-checkout-after-suspension-cleared`). Add migration `004_patron_suspension.sql` and `DELETE /v1/patrons/{patronId}/suspension`.
>
> ### Clarifying product questions
>
> 1. **Threshold and window:** Should the hold trigger after **2 assessed late fees within a rolling 90 days** (proposed default), or after a lifetime count of N fees? Should pre-existing persisted late fees count toward the threshold, and should every positive late fee count regardless of `overdue_days` or amount? If you prefer a different threshold/window, please specify it.
> 2. **Lifting the hold:** Should holds be cleared manually by a Librarian through a REST endpoint such as `DELETE /v1/patrons/{patronId}/suspension` (proposed), or should they expire automatically after a duration? If cleared manually, should clearing reset the late-fee count baseline so only fees assessed after the clear count toward a new hold, or should historical late fees remain in the window and allow an immediate re-suspension on the next late fee?
> 3. **Hold scope:** Please confirm the hold blocks only new `CheckOutLoan` requests while existing returns, contact updates, and contact erasure remain allowed, and the hold survives contact erasure.
> 4. **External contract:** Should `PatronSuspended` publish a new integration contract such as `lending.integration.patron_suspended.v1`, or remain internal with suspension fields exposed through patron read responses (proposed)? If you want an external contract, should `PatronSuspensionCleared` also be published?
> 5. **Determinism acceptance:** Should “deterministic across repeated runs” mean identical normalized HTTP outcomes, ordered domain events, audit entries, outbox event types, and suspension state with fixed timestamps and idempotent duplicate deliveries (proposed), or must trace/outbox payloads also be byte-identical including generated request IDs and trace IDs? Should the repeat check be part of CI (`-count=3` or a dedicated repeat test)?

### Wave 2 Phase A — Product-Owner Answers & Pin (Verbatim)

> Approved and pinned with these product decisions:
>
> 1. **Threshold and window:** Confirmed — trigger a suspension hold after **2 assessed late fees within a rolling 90-day window** (inclusive, ending at the triggering fee's `assessed_at`). Every distinct loan's positive late fee counts regardless of `overdue_days` or amount, including pre-existing persisted late fees inside the window.
> 2. **Lifting the hold:** Confirmed — holds are cleared manually by a Librarian via `DELETE /v1/patrons/{patronId}/suspension` (no automatic expiration). **Clearing resets the late-fee count baseline:** only late fees assessed *after* `cleared_at` count toward triggering a future suspension hold.
> 3. **Hold scope:** Confirmed — the hold blocks only new `CheckOutLoan` requests. Existing returns, contact updates, contact erasure, and reads remain allowed; the hold survives contact erasure, and clearing the hold remains allowed after erasure. Keep patron `full_name`, `email`, and `phone` out of suspension events, audit entries, outbox rows, and integration contracts.
> 4. **External contract:** Confirmed — keep `PatronSuspended` and `PatronSuspensionCleared` internal (no new external integration contract), exposing suspension state through patron read responses.
> 5. **Determinism acceptance:** Confirmed — deterministic across repeated runs means identical normalized HTTP outcomes, ordered domain events/state transitions, audit entries, outbox event types/contracts, and suspension state with fixed timestamps and idempotent duplicate deliveries; generated request/trace IDs do not need to be byte-identical. Keep the repeat determinism check in the integration suite and CI.
>
> Please update the specs first, ensure all spec gates pass, then implement Wave 2 and satisfy all project gates (`gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race ./...`, `go-arch-lint check`, `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, `gosec`, live PostgreSQL `testcontainers-go` tests with trace capture, `choreo verify`, `choreo diff -base ./specs -head <trace>`, and repeated-run trace comparison `run1` vs `run2`).

### Wave 2 Phase B — Oracle Loop Summary

- **Round 1 Oracle** (`31cc2dd0-466f-46ad-bd82-a4ff72992994`): `FAIL` (1 HIGH: async `CheckoutCopyPolicy` vs `ReturnLoan` copy race; 5 LOW: missing `PatronSuspensionPolicy` spectest, Wave 2 integration coverage gaps for rules 38/41/43, `outboxSequenceAfter` read raw metadata keys instead of canonical `messaging.Meta*` constants, erasure used server time instead of fixed timestamp, `infra.md` `tool` block wording drift). Verbatim report passed back to builder with zero coordinator hints.
- **Round 2 Oracle** (`1a688d67-8306-46f1-b442-e423b855f3f7`): **`PASS`** (0 BLOCKER, 0 HIGH, 0 MEDIUM, 2 LOW: no live HTTP 404 test for unknown-patron `ClearPatronSuspension`, duplicate `LateFeeAssessed` test cannot observe non-outbox `PatronSuspended` emission directly).
- **Host-side Wave 2 verification:** `eventsalsa check-events -dir .` passed, `eventsalsa check-specs -dir . -level strict` passed, `choreo lint -strict ./specs` passed (1 context, 18 scenarios), `go vet ./...` passed, `go vet -tags=integration ./...` passed, `go test -race -count=1 ./...` passed, `go-arch-lint check` passed, `buf lint` passed, `gosec -exclude-generated` passed, `testcontainers-go` PostgreSQL 16 `integration_test` run1 (`14.843s`) & run2 (`14.959s`) passed, `choreo verify` passed (1 context, 100 trace nodes on both runs), `choreo diff -base ./specs -head run1` = `+0 / -0 / ~0`, `choreo diff -base ./specs -head run2` = `+0 / -0 / ~0`, `choreo diff -base run1 -head run2` = `+0 / -0 / ~0`.
