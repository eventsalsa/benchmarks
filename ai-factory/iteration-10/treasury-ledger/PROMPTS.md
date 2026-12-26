# Iteration 10 — `treasury-ledger` Prompts & Spec Negotiation Log

## Baseline Environment

- **Date (UTC):** `2026-12-26T13:16:57Z`
- **Branch:** `feat/iter10-treasury-ledger`
- **Project Directory:** `ai-factory/iteration-10/treasury-ledger/`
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

> Build a treasury transfer and settlement backend (two bounded contexts: transfers and ledger) with a REST API, signed payment-provider webhooks, and PostgreSQL storage. When a transfer settles, ledger posting and customer notification must both be triggered atomically. Use event sourcing with periodic snapshots, keep sensitive banking details encrypted, and verify end-to-end with live PostgreSQL tests plus a Venom E2E API test suite running against a live containerized stack with a real message broker. Follow the repo's spec-first workflow and pause with your proposed specs before coding.

### Wave 1 Phase A — Builder Spec Proposal & Questions (Verbatim)

> Gate 1 (Spec-First Proposal) is ready and validated cleanly. No `go.mod`, contracts, schemas, or application code have been created yet—paused here awaiting confirmation before proceeding to Builder implementation.
>
> ### Proposed Specification Bundle (`specs/`)
>
> **System & Journey:**
> - `specs/infra.md` — Monolith-first layout (`services/backend/`, `contracts/`, `infra/`, `testing/e2e/api/`), two runnable entrypoints (`cmd/server` for OpenAPI/`ogen` REST API + signed webhooks, `cmd/worker` for `consumer.Daemon` + `watermill-sql/v4` `forwarder` + NATS JetStream routers), PostgreSQL 16+ schema isolation (`infrastructure`, `transfers`, `ledger`), `pgxpool` sizing, bearer auth/RBAC role map, Watermill router middleware order (`PoisonQueueWithFilter` -> bounded `Retry` -> `Recoverer` -> `SkipDestroyed`/`Decrypt` -> handler, scoped per consumer handler, never global around `forwarder`), and verification stack (`testcontainers-go` + Docker Compose + Venom E2E).
> - `specs/journeys/transfer-settlement.choreo` & `specs/journeys/transfer-settlement.md` — Cross-context transfer settlement saga, SLAs, compensation (`ReverseJournalEntry`), and post-settlement erasure isolation.
>
> **Bounded Context 1: `transfers`**
> - `specs/transfers/transfers.choreo`, `specs/transfers/domain.md`, `specs/transfers/infra.md`, `specs/transfers/scenarios/transfer-lifecycle.choreo`
> - **Aggregate:** `Transfer` (`snapshot every 3`, encrypted via `[Gzip, encrypt]` transformer).
> - **Sensitive fields (`@encrypt(erasable)`):** `beneficiary_name`, `beneficiary_account_number`, `beneficiary_routing_number` on `TransferInitiated v1` (DEK scope `transfer_banking`, keyed by `transfer_id`). Cross-context contract `transfers.integration.transfer_settled.v1` excludes all PII/banking fields.
> - **Commands & Actors/Externals:**
>   - `TreasuryOperator`: `InitiateTransfer`, `CancelTransfer`, `EraseTransferBankingDetails`
>   - `PaymentProvider` (inbound via `"PaymentProvider Inbound ACL"`, HMAC-SHA256 + timestamp-verified webhook `POST /webhooks/payment-provider`): `RecordProviderSettlement`, `RecordProviderFailure`
>   - `ProviderSubmissionPolicy`: on `TransferInitiated`, calls `PaymentProvider` via `"PaymentProvider Outbound ACL"` and dispatches `MarkTransferSubmitted`
>   - `SettlementNotificationPolicy`: on `TransferSettled`, dispatches `NotifyCustomerOfSettlement`
>   - `NotificationDeliveryPolicy` & `FailureNotificationPolicy`: call `NotificationGateway` via `"Notification Outbound ACL"`
> - **Atomic Settlement Fan-Out:** Single `consumer.TxReactor` on `TransferSettled` writes both `transfers.integration.transfer_settled.v1` and `transfers.command.notify_customer_of_settlement.v1` into `outbox_messages` (`watermill-sql/v4` + `forwarder.NewPublisher`, `BYTEA` payload) in the same PostgreSQL transaction as the consumer checkpoint.
> - **Projections:** `transfer_summaries` (inline, with `account_number_bidx` HMAC blind index nulled on erasure) and `transfer_audit_log` (async).
> - **Cross-aggregate idempotency:** Unique constraint on `transfers.transfer_idempotency_keys(idempotency_key)` enforced inside the write transaction.
>
> **Bounded Context 2: `ledger`**
> - `specs/ledger/ledger.choreo`, `specs/ledger/domain.md`, `specs/ledger/infra.md`, `specs/ledger/scenarios/journal-reversal.choreo`
> - **Aggregate:** `JournalEntry` (`snapshot every 5`, unencrypted — no PII).
> - **Commands & Actors/Policies:**
>   - `TransferSettledPolicy`: on contract `transfers.integration.transfer_settled.v1` via `"TransferSettled Inbound ACL"`, dispatches `PostSettlementEntry` (UUIDv5 `entry_id` derived from `transfer_id` for idempotent OCC).
>   - `FinanceController`: `ReverseJournalEntry` (compensating balanced reversal, immutable history).
> - **Projections:** `account_balances` (inline, updated atomically with debit/credit idempotency table `ledger.account_balance_entries`) and `journal_entries` (async).
>
> ### Gate 1 Validation Output
> ```
> Choreography spec lint passed (2 context(s), 6 scenario(s))
> Specs bundle check passed (.)
> ```
> Commands executed: `choreo fmt -w ./specs && choreo lint -strict ./specs && eventsalsa check-specs -dir .` (exit 0).
>
> ### Open Questions / Confirmations Needed Before Coding
> 1. **Message broker:** Spec proposes **NATS JetStream** (`watermill-nats/v2`) for the real broker in the containerized stack. Confirm or request an alternative (e.g., RabbitMQ/Redpanda).
> 2. **Process topology:** Spec proposes split **`cmd/server`** and **`cmd/worker`** binaries. Confirm if you prefer this over a single unified binary.
> 3. **Outbox partitioning:** `outbox_messages` defaults to unpartitioned `BYTEA`. Confirm if you want daily `created_at` range partitioning instead.
> 4. Once confirmed, I will proceed through the Builder increments (Contracts + Domain + `spectest` -> Persistence + Migrations + Codegen -> CQRS + Watermill/NATS + OpenAPI/`ogen` + `bootstrap` + `cmd/` + live PostgreSQL tests + Docker Compose + Venom E2E + `choreo verify`).

### Wave 1 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned as proposed. Answers to your three open questions:
> 1. **Message broker:** Confirmed — NATS JetStream is approved for the containerized stack.
> 2. **Process topology:** Confirmed — split API server and background worker binaries are approved, with both running in the containerized stack.
> 3. **Outbox partitioning:** Confirmed — unpartitioned storage is approved.
>
> Additional product confirmations:
> - **Atomic settlement fan-out:** Confirmed that recording a settled transfer triggers both ledger posting and customer settlement notification atomically, with neither left orphaned without the other, and with all beneficiary banking details kept out of the ledger and customer notifications.
> - **Webhooks & terminal states:** Confirmed that payment-provider webhooks verify authenticity and replay/timestamp freshness with non-disclosing error responses on invalid requests, duplicate settlement or failure callbacks are idempotent no-ops, and conflicting terminal transitions are rejected.
> - **Banking detail erasure & reversals:** Confirmed that beneficiary banking details may only be erased once a transfer is terminal (`Settled`, `Failed`, or `Cancelled`), erasure does not affect immutable ledger records, and finance controllers may post balanced compensating reversals for posted journal entries.
>
> Gate 1 is frozen. Please proceed to implementation.

### Environment Notes (Wave 1 Phase B)

- Shared host port allocation: port `5432` is already in use on the host and sibling projects run concurrently; builder instructed to use Compose project name `iter10-treasury-ledger`, bind any host-exposed ports in `18200-18299`, and tear down with `docker compose down -v` after running E2E.

---

## Wave 1 — Phase B (Oracle Loop)

### Wave 1 Phase B — Oracle Round 1

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 9/9 `PASS` on live `iter10-treasury-ledger-oa-r1` stack; 1 Critical, 2 Major, 2 Minor)
  - Critical: Poison messages never route to `eventsalsa.poison`; both durable JetStream consumers (`transfers-notify-customer`, `ledger-transfer-settled`) loop indefinitely with `max_deliver: -1`, causing head-of-line blocking; validly-encoded `NotifyCustomerOfSettlement` messages for missing `transfer_id` are silently ACK'd.
  - Major: All OpenAPI/`ogen` request decoding & validation errors return HTTP `500` instead of `400 Bad Request`.
  - Major: Signed webhook with empty `transfer_id` returns HTTP `500` instead of `400 Bad Request`.
  - Minor: Parallel duplicate `InitiateTransfer` with identical `transfer_id` and `idempotency_key` returns `409` for losers instead of idempotent `202`; non-JSON 404 body on unknown routes.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go-arch-lint`, `check-specs`, `check-events`, `choreo lint -strict`, `buf lint`, `go generate`, `go test -race` all `PASS`; `golangci-lint` 3 issues, `gosec` 2 issues; 2/2 integration tests `PASS`; 1 Critical, 5 Major, 4 Minor)
  - Critical: Zero `.choreo` scenario tracing — `eventsalsa.dev/choreo` absent from `go.mod` and tests, 0/6 scenarios traced, `choreo verify`/`diff` blocked.
  - Major: DLQ / poison queue routing unreachable in both Watermill subscribers (swallows `command.IsRejected(err)` and fails to wrap decode/parse errors with `failure.Permanent`).
  - Major: OpenAPI `NewError` maps malformed requests / invalid parameters to `500` instead of `400`.
  - Major: `golangci-lint` failures (2 `errcheck` on `resp.Body.Close()`, 1 `ineffassign`).
  - Major: Incomplete integration test coverage of async worker, outbox relay, gateways, and `spectest` 1:1 spec closure.
  - Major: Hardcoded fallback bearer tokens (`dev-operator-token`, etc.) in `internal/bootstrap/config.go` when env vars are unset.
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 2

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 9/9 `PASS` on live `iter10-treasury-ledger-oa-r2` stack; all Round 1 findings fixed; 0 Critical, 0 Major, 2 Minor)
  - Minor: Hyphens/whitespace-only `beneficiary_account_number` (`"---   ---"`) accepted leaving `account_number_bidx` NULL; PostgreSQL server reports `idle_in_transaction_session_timeout = 0` (per-connection DSN not visible under blindness).
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all symbolic gates `gofmt`, `check-specs`, `check-events`, `choreo lint -strict`, `go-arch-lint`, `go vet`, `go test -race`, `go generate`, `golangci-lint`, `gosec`, `buf lint`, 8/8 integration tests `PASS`; 2 Critical, 7 Minor)
  - Critical: `integration_test/choreo_trace_test.go` is 100% synthetic/stubbed tracing (`return nil` no-op callbacks, never hits DB/buses/HTTP/outbox/subscribers/gateways), making `choreo verify` (143 nodes) and `choreo diff` (`+0/-0/~0`) vacuous.
  - Critical: Scenario `"transfer-cancelled-by-operator"` (`specs/transfers/scenarios/transfer-lifecycle.choreo`) declares `MarkTransferSubmitted -> TransferSubmitted` followed by succeeding `CancelTransfer`, contradicting `transfers/domain.md` Rule 5 and real `DecideCancelTransfer` (`ErrInvalidTransferState`).
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL`)
- Verbatim Oracle B report forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 3

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 9/9 `PASS` on live `iter10-treasury-ledger-oa-r3` stack; full `eventsalsa.poison` DLQ, auth/RBAC, webhook, atomic fan-out, crypto-shredding, and ledger conservation green; 0 Critical, 1 Major, 1 Minor)
  - Major: Concurrent `POST /api/v1/transfers` with identical `transfer_id` and differing `idempotency_key` returns HTTP `500` instead of `409 Conflict` (reproduced across 3 parallel trials).
  - Minor: Wrong HTTP method on `ogen` routes returns empty `405` body without JSON `ErrorResponse`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `PASS` (all static gates, `go generate`, `buf lint`, `golangci-lint`, `gosec`, 8/8 integration suites `PASS`; **`choreo verify` `PASS` (2 contexts, 140 trace nodes), `choreo diff` `+0 / -0 / ~0 nodes, 0 touched flows`, `choreo check` `PASS`**; 0 Critical, 0 Major, 4 Minor)
- **Round Verdict:** `FAIL` (Oracle A `FAIL`, Oracle B `PASS`)
- Verbatim Oracle A report forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 4

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 9/9 `PASS` on live `iter10-treasury-ledger-oa-r4` stack; 10× concurrent same-`transfer_id` + differing-`idempotency_key` returns `1×202, 9×409`; JSON `405` on all 18 wrong-method probes; full `eventsalsa.poison` DLQ, auth/RBAC, webhook, atomic fan-out, crypto-shredding, and double-entry conservation green; 0 Critical, 0 Major, 2 Minor)
  - Minor: `POST /healthz` and `POST /readyz` accept non-GET methods; slightly differing non-disclosing `400` messages between `ogen` decode errors and domain validation.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `PASS` (all static gates, `go generate`, `buf lint`, `golangci-lint`, `gosec`, 8/8 integration suites `PASS`; **`choreo verify` `PASS` (2 contexts, 140 trace nodes), `choreo diff` `+0 / -0 / ~0 nodes, 0 touched flows`, `choreo check` `PASS`**; 0 Critical, 0 Major, 5 Minor)
- **Round Verdict:** **`PASS`** (BOTH Oracle A and Oracle B `PASS` — **Wave 1 COMPLETE**)

---

## Wave 2 — Day-2 Evolution

### Wave 2 Prompt (Verbatim)

> Upgrade the settlement integration contract to v2 (renaming/adding settlement metadata) without breaking existing consumers, introduce a separate compliance review step only for high-value settlements while keeping standard ledger posting on every settlement, and extend the live tests and Venom E2E API suite to cover the evolution. Follow the repo's spec-first workflow and pause with your proposed spec updates before coding.

### Wave 2 Phase A — Builder Spec Proposal & Questions (Verbatim)

> Wave 2 Gate 1 (Spec-First Evolution Proposal) is updated and validated cleanly. No Go code, `.proto`, `openapi.yaml`, migrations, or Docker/Venom files have been modified yet—paused here awaiting confirmation before coding.
>
> ### Proposed Wave 2 Spec Updates (`specs/`)
>
> 1. **Backward-Compatible Contract Upgrade (`v1` preserved alongside `v2`):**
>    - `specs/transfers/transfers.choreo`, `specs/transfers/domain.md`, `specs/transfers/infra.md`:
>      - Marked `event TransferSettled v1 frozen` (immutable) and added `event TransferSettled v2 upcasts v1` adding `settlement_rail: string` (default `"WIRE"`) and `settlement_batch_id: string` (default `"legacy-v1"` on upcast / `"standard-<YYYY-MM-DD>"` on new settlements).
>      - Kept `contract transfers.integration.transfer_settled.v1` published side-by-side (zero breaking change for existing v1 consumers) and added `contract transfers.integration.transfer_settled.v2` via `"TransferSettled V2 Outbound ACL"`, renaming `provider_reference` -> `external_settlement_ref` and adding `settlement_rail` and `settlement_batch_id` (strictly non-PII).
>      - Single `consumer.TxReactor` writes all three messages (`v1` contract, `v2` contract, and `NotifyCustomerOfSettlement` command) atomically inside the same PostgreSQL transaction as the consumer checkpoint.
>      - `eventmap-gen` will use `-upcast TransferSettled.v1->v2` for compile-time upcasting.
>
> 2. **High-Value Settlement Compliance Review (Guarded Policy, Non-Blocking Ledger Posting):**
>    - `specs/ledger/ledger.choreo`, `specs/ledger/domain.md`, `specs/ledger/infra.md`:
>      - `TransferSettledPolicy` keeps unconditional `PostSettlementEntry` on **both** `v1` and `v2` contracts (every settlement posts to the ledger normally; UUIDv5 `entry_id` guarantees idempotency across overlapping `v1`/`v2` deliveries).
>      - Added guarded rule: `on contract transfers.integration.transfer_settled.v2 via "TransferSettled V2 Inbound ACL" when "high-value settlement" { dispatches RequestComplianceReview }`.
>      - Proposed threshold: **`amount_minor >= 1_000_000`** (`>= 10,000.00` major units in USD/EUR/GBP).
>      - Added `ComplianceReviewRequested v1` and `ComplianceReviewCompleted v1` events on `JournalEntry`, `RequestComplianceReview` and `CompleteComplianceReview` commands, `ComplianceOfficer` actor (decisions: `approved` or `flagged`), and `compliance_reviews` async projection.
>
> 3. **New Scenario:**
>    - `specs/journeys/transfer-settlement.choreo`: added `"high-value-transfer-settlement-compliance-review"` covering standard posting + guarded `RequestComplianceReview` + `CompleteComplianceReview` by `ComplianceOfficer`.
>
> ### Validation Output
> ```
> Choreography spec lint passed (2 context(s), 7 scenario(s))
> Specs bundle check passed (.)
> ```
> Commands executed: `choreo fmt -w ./specs && choreo lint -strict ./specs && eventsalsa check-specs -dir .` (exit 0).
>
> ### Open Product Questions Before Coding
> 1. **High-value threshold:** Confirm **`amount_minor >= 1_000_000`** (`10,000.00` major units) across `USD`/`EUR`/`GBP`, or specify per-currency thresholds.
> 2. **Compliance review role & API:** Confirm adding a `compliance_officer` bearer role (`COMPLIANCE_OFFICER_BEARER_TOKEN`) for `POST /api/v1/ledger/entries/{entry_id}/compliance-review/complete` and `GET /api/v1/ledger/compliance-reviews` (auditor/controller/operator read access).
> 3. **V2 settlement metadata fields:** Confirm renaming `provider_reference` -> `external_settlement_ref` and adding `settlement_rail` + `settlement_batch_id` (optionally passed on the settlement webhook payload, with defaults `"WIRE"` and `"standard-<YYYY-MM-DD>"` when omitted).
> 4. Once confirmed, I will implement the Wave 2 changes, update migrations/codegen/OpenAPI/Protobuf, run full verification (`check-events -against`, `choreo verify`, `go test -race`, live PostgreSQL tests, `gosec`, `golangci-lint`, `go-arch-lint`), and run the extended Venom E2E suite against the live containerized stack.

### Wave 2 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned. Answers to your three product questions:
> 1. **High-value threshold:** Confirmed — `amount_minor >= 1_000_000` (`10,000.00` major units, inclusive) across `USD`, `EUR`, and `GBP`.
> 2. **Compliance review role & API:** Confirmed — add the `compliance_officer` role for completing compliance reviews (`POST /api/v1/ledger/entries/{entry_id}/compliance-review/complete`), with read access to `GET /api/v1/ledger/compliance-reviews` across `compliance_officer`, `finance_controller`, `treasury_operator`, and `auditor`.
> 3. **V2 settlement metadata fields:** Confirmed — rename `provider_reference` to `external_settlement_ref` and add `settlement_rail` (default `"WIRE"` when omitted) and `settlement_batch_id` (default `"standard-<YYYY-MM-DD>"` when omitted) while keeping `v1` published unchanged side-by-side and strictly excluding all beneficiary PII from both contracts.
>
> Additional confirmation: standard ledger posting must run unconditionally for every settlement (both standard and high-value), compliance review triggers only for high-value settlements and is non-blocking, and historical stored v1 settlements must remain readable.
>
> Wave 2 Gate 1 is frozen. Please proceed to implementation and extend the live PostgreSQL tests and Venom E2E API suite.

---

## Wave 2 — Phase B (Oracle Loop)

### Wave 2 Phase B — Oracle Round 1

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 11/11 `PASS` on live `iter10-treasury-ledger-w2-oa-r1` stack; 3-message atomic outbox, `999_999` vs `1_000_000` boundary, `compliance_officer` RBAC, parallel conflicting decisions, out-of-order `v1`/`v2`, `eventsalsa.poison` DLQ, and double-entry conservation green; 0 Critical, 0 Major, 2 Minor)
  - Minor: `specs/infra.md` rules 3–5 and `specs/journeys/transfer-settlement.md` items 1–2 stale relative to Wave 2.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `buf lint`, `golangci-lint`, `gosec`, 9/9 integration suites `PASS`; **`choreo verify` 213 nodes, `choreo diff` `+0 / -0 / ~0`, W1→W2 spec & trace diffs `+73 / -0 / ~3`, `choreo check` `PASS`**; 0 Critical, 2 Major, 3 Minor)
  - Major: Whole-system `specs/infra.md` and `specs/journeys/transfer-settlement.md` drift from Wave 2 runtime, migrations, and auth.
  - Major: No database-backed historical `TransferSettled v1 -> v2` upcasting test (in-memory struct used instead of PostgreSQL `transfers.events` row).
  - Minor: `choreo_trace_test.go` passes `st.Events[len-1]` (`ComplianceReviewRequested`) instead of `JournalEntryPosted` to `jeProj.Handle`; minor `spectest` & stale comment gaps.
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL`)
- Verbatim Oracle B report forwarded to builder with zero coordinator hints.

### Wave 2 Phase B — Oracle Round 2

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 11/11 `PASS` on live `iter10-treasury-ledger-w2-oa-r2` stack; 3-msg atomic outbox, `999_999` vs `1_000_000` threshold, parallel conflicting decisions, out-of-order `v1`/`v2`, `eventsalsa.poison` DLQ with zero HOL blocking, double-entry conservation, and zero raw PII verified; 0 Critical, 1 Major, 3 Minor)
  - Major: `compliance_officer` denied `GetAccountBalances` (`403 Forbidden`), violating `specs/infra.md` Rule 5 ("`compliance_officer` for completing compliance reviews and ledger reads").
  - Minor: `idle_in_transaction_session_timeout` is `0` on PostgreSQL (`infra/docker-compose.yml` omits `-c idle_in_transaction_session_timeout=30s`).
  - Minor: Signed webhook returns `404` on unknown `transfer_id`; ignored `uuid.Parse` errors in delivery mappers.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `PASS` (all static gates, `go generate`, `buf lint`, `golangci-lint`, `gosec`, `check-specs`, `check-events`, `choreo lint -strict`, `choreo verify` 213 nodes, `choreo diff` `+0 / -0 / ~0`, W1→W2 spec & trace diffs `+73 / -0 / ~3`, `choreo check`, and DB-backed `TransferSettled v1 -> v2` upcasting `PASS`; 0 Critical, 0 Major, 5 Minor)
  - Minor (matches Oracle A Major): `specs/infra.md` Rule 5 vs `delivery/http/auth.go:48` omits `RoleComplianceOfficer` from `GetAccountBalancesOperation`.
  - Minor: `specs/transfers/domain.md` Rule 6 omits `settlement_rail`/`settlement_batch_id`; `runComplianceProjection` reads only `st.Events[len-1]`; `choreo_trace_test.go` invokes HTTP clients/reactors/subscribers with `RecordStepCtx` wrappers; `cmd/worker` requires HTTP bearer/webhook env vars; `choreo`/`choreo/trace` listed `// indirect` in `go.mod`.
- **Round Verdict:** `FAIL` (Oracle A `FAIL`, Oracle B `PASS`)
- Verbatim Oracle A report forwarded to builder for Round 3 (final Wave 2 round) with zero coordinator hints.

### Wave 2 Phase B — Oracle Round 3 (Final)

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 11/11 `PASS` on live `iter10-treasury-ledger-w2-oa-r3` stack; W2 R2 fixes verified (`compliance_officer` `GetAccountBalances` `200`, PostgreSQL `idle_in_transaction_session_timeout = 30s`); atomic 3-message outbox fan-out, v1/v2 protobuf fields, `999_999` vs `1_000_000` boundary, full 4-role RBAC + fail-closed env tokens, parallel conflicting compliance/reversal decisions, out-of-order `v1`/`v2`, `eventsalsa.poison` DLQ with zero HOL blocking, double-entry conservation, and zero raw PII scan all green; 0 Critical, 0 Major, 0 Minor)
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `PASS` (all static gates, `go generate`, `buf lint`, `golangci-lint`, `gosec`, `check-specs`, `check-events`, `choreo lint -strict`, unit/integration suites, `choreo verify` 213 nodes, `choreo diff` `+0 / -0 / ~0`, W1→W2 spec & trace diffs `+73 / -0 / ~3`, `choreo check`, and DB-backed `TransferSettled v1 -> v2` upcasting `PASS`; 0 Critical, 0 Major, 2 Minor)
  - Minor: Dual command dispatch in `TransferSettledV2` inbound ACL (directly implements locked spec); duplicate `v1` upcast default logic in domain `EvolveTransfer`.
- **Final Wave 2 Verdict:** **`PASS`** (Oracle A `PASS` / Oracle B `PASS`)
