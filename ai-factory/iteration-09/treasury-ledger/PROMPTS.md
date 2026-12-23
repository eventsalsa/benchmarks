# Prompts & Q&A Archive — Iteration 9 `treasury-ledger`

- **Date:** 2026-12-23 (`2026-12-23T16:10:20Z`)
- **Branch:** `feat/iter09-treasury-ledger`
- **Project Directory:** `ai-factory/iteration-09/treasury-ledger/`
- **CLI Versions:**
  - `eventsalsa version 0.0.20`
  - `choreo version 0.0.23`
- **Initialization Command:**
  ```bash
  eventsalsa init -packs recommended -addons monorepo,openapi-ogen
  ```
- **Runner / Model:** `grok-bridge` (`deepseek-flash`, `reasoning_effort: high`)
- **Isolation:** Sandboxed `cwd` set strictly to `/tmp/wt-iter9-treasury-ledger/ai-factory/iteration-09/treasury-ledger/` for every builder and Oracle session; no `replace` directives or `go.work` pins.

## Environment Notes

- Inside the `grok-bridge` sandbox, `/var/run/docker.sock` is denied. Builder live tests ran against an explicit opt-in `TEST_DATABASE_ADMIN_URL` isolated per-run PostgreSQL database.
- On the host (Docker `29.10.2`), the coordinator ran the full `testcontainers-go` PostgreSQL suite for both Wave 1 (`33.108s`) and Wave 2 (`34.594s`) with trace capture, `choreo verify`, and `choreo diff`.
- Oracle sessions ran strictly read-only with no Docker/PostgreSQL access; they audited code, specs, contracts, and executable static/unit gates.

---

## Wave 1 — Greenfield

### Wave 1 Phase A Prompt (Verbatim)

> Build a treasury transfer and settlement backend (two bounded contexts: transfers and ledger) with a REST API, signed payment-provider webhooks, and PostgreSQL storage. When a transfer settles, ledger posting and customer notification must both be triggered atomically. Use event sourcing with periodic snapshots, keep sensitive banking details encrypted, verify with live PostgreSQL tests, and pause with your proposed specs before coding.

(Builder wrapper included only workspace path, strict isolation rule, no `replace`/`go.work` pins, and no `git commit`/`git push`/`git reset --hard`/`gh`.)

### Wave 1 Phase A Builder Proposal & Confirmation Items

Builder paused with no files changed and proposed a Gate 1 spec bundle covering `transfers` and `ledger` bounded contexts, `Transfer` and `JournalEntry` aggregates, `@encrypt(rotatable)` banking-detail encryption, REST API + HMAC webhooks, PostgreSQL storage, `SettlementFanout` `consumer.TxReactor` atomic outbox fan-out, and live PostgreSQL integration tests.

Builder asked 3 confirmation items:
1. **Atomic trigger boundary:** Both trigger rows commit in the settlement fan-out transaction immediately after `TransferSettled`. If you require the trigger rows to share the same transaction as the `TransferSettled` event append, I can move them into a custom settlement write path.
2. **Customer notification transport:** Configurable HTTP webhook endpoint with `Idempotency-Key: <transfer_id>` and no banking details.
3. **Authentication model:** Environment-provisioned bearer tokens with `customer` and `ledger_reader` roles, plus provider HMAC signatures for webhooks.

### Wave 1 Phase A Product Owner Response (Verbatim)

> Confirmed on all three items:
> 1. **Atomic trigger boundary:** Committing both trigger rows (ledger posting and customer notification) together in the single atomic settlement fan-out transaction immediately after settlement is recorded is acceptable, provided recovery replays from the checkpoint on crash so neither trigger can be left orphaned without the other.
> 2. **Customer notification transport:** Yes — a configurable HTTP webhook endpoint with `Idempotency-Key: <transfer_id>` and strictly no sensitive banking details in the payload.
> 3. **Authentication model:** Yes — environment-provisioned bearer tokens with `customer` (owner-scoped) and `ledger_reader` roles, plus HMAC-signed payment-provider webhooks with replay/clock-skew protection and constant-time comparison.
>
> The rest of the business rules look good as proposed (terminal `settled`/`failed` states acknowledging stale/duplicate/conflicting callbacks with `200` no-op, masked account last-four only in projections and API responses, encrypted banking details at rest, and periodic snapshots).
>
> This specification is now **pinned**. Please materialize `specs/` and `contracts/`, implement the backend end-to-end inside `/tmp/wt-iter9-treasury-ledger/ai-factory/iteration-09/treasury-ledger/`, and verify against all project gates:
> - `gofmt`
> - `go vet ./...` and `go vet -tags=integration ./...`
> - `go generate` idempotency
> - `go test -race ./...`
> - `go-arch-lint check`
> - `buf lint`
> - `eventsalsa check-specs` and `eventsalsa check-events`
> - `choreo lint -strict`
> - Live PostgreSQL `testcontainers-go` integration tests with trace capture (avoid `rtk` for `go test -tags=integration -c`)
> - `choreo verify`
> - `choreo diff -base ./specs -head <trace>`

### Wave 1 Oracle Loop Summary

Each Oracle was a fresh read-only `grok-bridge` session given only `AGENTS.md`, `.agents/`, `specs/`, and `contracts/`. On `FAIL`, the Oracle's own report was forwarded verbatim to the builder with zero coordinator hints.

| Round | Session ID | Verdict | Findings | Turns | Duration |
| :--- | :--- | :--- | :--- | ---: | ---: |
| Oracle R1 | `d9bb6e64-56d3-49dc-9f11-70f3e1a1afa8` | `FAIL` | 0 Critical, 6 Major, 11 Minor | 27 | 449s |
| Oracle R2 | `ed90fea5-0186-4e56-80a6-96280a6ec7e5` | `FAIL` | 0 Critical, 3 Major, 6 Minor | 33 | 360s |
| Oracle R3 | `986ac90d-bf67-411c-901a-6ed13672c3c6` | `FAIL` | 1 Critical, 4 Major, 6 Minor | 51 | 449s |
| Oracle R4 | `f6eefe54-bfde-4f83-a971-9188a7465e1c` | `FAIL` | 0 Critical, 2 Major, 3 Minor, 1 Note | 52 | 473s |
| Oracle R5 | `263e713e-819b-4bd9-a197-ec646310cb96` | `PASS` | 0 Critical, 0 Major, 5 Minor, 3 Notes | 53 | 382s |

Host verification after Wave 1 `PASS`:
- `testcontainers-go` PostgreSQL integration suite: `ok example.com/treasury-ledger/integration_test 33.108s`
- `choreo verify`: `2 context(s), 67 trace node(s)`
- `choreo diff`: `+0 / -0 / ~0 nodes, 0 touched flows`

---

## Wave 2 — Day-2 Evolution

### Wave 2 Phase A Prompt (Verbatim)

> Upgrade the settlement integration contract to v2 (renaming/adding settlement metadata) without breaking existing consumers, and introduce a separate compliance review step only for high-value settlements while keeping standard ledger posting on every settlement.

(Builder wrapper included only workspace path, strict isolation rule, no `replace`/`go.work` pins, no git commit/push/reset/gh, and instruction to pause with proposed Wave 2 spec updates/questions before coding.)

### Wave 2 Phase A Builder Proposal & Questions

Builder paused with no files changed and proposed:
- Additive `contracts/protos/transfers/v2/transfer_settled.proto` (`debit_account`/`credit_account` renamed from `debit_account_id`/`credit_account_id`, plus `customer_id`, `provider_reference`, and `provider_event_id` added) on topic `transfers.integration.transfer_settled.v2`, dual-published atomically with frozen v1; `ledger` remains subscribed to v1.
- New `compliance` bounded context (`ComplianceReview` aggregate, `HighValueSettlementPolicy` guarded by threshold, `RequestComplianceReview`, `RecordComplianceDecision`, `compliance_reviews` read model, `compliance` schema).

Builder asked 8 product questions:
1. v2 field names and renames
2. v1 consumer migration (keep ledger on v1)
3. High-value threshold (per-currency minor units, inclusive, absent/invalid config handling)
4. Compliance ownership and reviewer integration (internal REST vs external callback)
5. Review lifecycle (`pending -> approved | rejected`)
6. Review effect on settlement (non-blocking, no hold/reversal in Wave 2)
7. Trigger boundary and failure isolation (independent consumption of v2)
8. Compliance API and roles (`GET`/`POST`, `compliance_reader`/`compliance_reviewer`, list/search?)

### Wave 2 Phase A Product Owner Response (Verbatim)

> Confirmed on all 8 items:
> 1. **v2 field names and renames:** Approved — rename `debit_account_id`/`credit_account_id` to `debit_account`/`credit_account` and add `customer_id`, `provider_reference`, and `provider_event_id` alongside `transfer_id`, `amount_minor`, `currency`, and `settled_at`. Keep all sensitive banking details excluded.
> 2. **v1 consumer migration:** Approved — freeze v1 unchanged, dual-publish v1 and v2, keep `ledger` subscribed to v1 so existing consumers remain unbroken, and have the new compliance context subscribe to v2.
> 3. **High-value threshold:** Approved — per-currency thresholds in minor units (e.g., `USD:1000000,EUR:1000000`) with inclusive comparison (`amount_minor >= threshold_minor`). Fail startup fast if the threshold configuration is missing or malformed; absent currency entries mean no review is triggered for that currency.
> 4. **Compliance ownership and reviewer integration:** Approved — separate `compliance` bounded context with authenticated internal REST endpoints and new roles (`compliance_reader` and `compliance_reviewer`). No external callback needed in Wave 2.
> 5. **Review lifecycle:** Approved — `pending -> approved | rejected` only, requiring reason and reviewer identity, no reopening, idempotent duplicate identical decisions, and rejection of conflicting terminal decisions. No escalation, expiry, or reassignment states needed.
> 6. **Review effect on settlement:** Approved — post-settlement, non-blocking compliance review. Standard ledger posting and customer notification continue unconditionally on every settlement. Holds and reversals are outside Wave 2.
> 7. **Trigger boundary and failure isolation:** Approved — emit v2 atomically alongside v1 and the notification trigger in the settlement fan-out transaction; the compliance context consumes v2 independently with its own checkpoint, retries, and metadata-only dead-letter handling so compliance failures never impact ledger posting or notifications.
> 8. **Compliance API and roles:** Approved — `GET /v1/compliance/reviews/{transfer_id}` (`compliance_reader` or `compliance_reviewer`) and `POST /v1/compliance/reviews/{transfer_id}/decision` (`compliance_reviewer`). No list/search endpoint needed in Wave 2.
>
> The Wave 2 specification is now **pinned**. Please update `specs/` and `contracts/` first, implement Wave 2 end-to-end inside `/tmp/wt-iter9-treasury-ledger/ai-factory/iteration-09/treasury-ledger/`, and verify all project gates:
> - `gofmt`
> - `go vet ./...` and `go vet -tags=integration ./...`
> - `go generate` idempotency
> - `go test -race ./...`
> - `golangci-lint run ./...` and integration-tag run
> - `gosec -exclude-generated ./...`
> - `go-arch-lint check`
> - `buf lint`
> - `eventsalsa check-specs` and `eventsalsa check-events`
> - `choreo lint -strict`
> - Live PostgreSQL integration tests with trace capture (avoid `rtk` for `go test -tags=integration -c`)
> - `choreo verify`
> - `choreo diff -base ./specs -head <trace>`

### Wave 2 Oracle Loop Summary

| Round | Session ID | Verdict | Findings | Turns | Duration |
| :--- | :--- | :--- | :--- | ---: | ---: |
| Oracle R1 | `cd170019-c24d-4109-a2fd-dd31bda611f0` | `PASS` | 0 Critical, 0 Major, 6 Minor, 5 Notes | 49 | 491s |

Host verification after Wave 2 `PASS`:
- `testcontainers-go` PostgreSQL integration suite: `ok example.com/treasury-ledger/integration_test 34.594s`
- `choreo verify`: `3 context(s), 102 trace node(s)`
- `choreo diff` (W2 spec vs W2 trace): `+0 / -0 / ~0 nodes, 0 touched flows`
- `choreo diff` (W1 spec vs W2 spec): `+36 / -1 / ~0 nodes, 8 touched flows`
- `choreo diff` (W1 trace vs W2 trace): `+36 / -1 / ~0 nodes, 8 touched flows`
