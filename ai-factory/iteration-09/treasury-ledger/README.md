# Iteration 9 — `treasury-ledger`

Event-sourced treasury transfer, double-entry ledger, and post-settlement compliance review backend built with `eventsalsa` (`v0.0.20`) and `choreo` (`v0.0.23`) across two benchmark waves (greenfield + day-2 contract/policy evolution). See [PROMPTS.md](PROMPTS.md) for the verbatim prompts, product-owner Q&A, and Oracle loop record.

## Bounded Contexts

- **`transfers`** — Transfer lifecycle (`pending -> processing -> settled|failed`), HMAC-SHA256 payment-provider webhooks, `@encrypt(rotatable)` banking-detail encryption with encrypted/gzipped snapshots (every 2 events), masked `transfer_summaries` projection, outbound payment submission and customer notification gateways, and atomic `SettlementFanoutReactor` (`consumer.TxReactor`) dual-publishing v1/v2 settlement contracts plus notification trigger with its checkpoint.
- **`ledger`** — Idempotent double-entry `JournalEntry` aggregate (snapshot every event), consuming frozen `transfers.integration.transfer_settled.v1`, inline `ledger_postings` and row-locked `account_balances` projections, and read endpoints.
- **`compliance`** *(Wave 2)* — Event-sourced `ComplianceReview` aggregate (`pending -> approved|rejected`, snapshot every 2 events), consuming `transfers.integration.transfer_settled.v2` with per-currency inclusive high-value thresholds (`COMPLIANCE_REVIEW_THRESHOLDS`), independent retry/metadata-only DLQ isolation, inline `compliance_reviews` projection, and internal REST endpoints (`compliance_reader`, `compliance_reviewer`).

## Contracts & Runtime

- OpenAPI 3 / `ogen`: `contracts/openapi/treasury/v1/openapi.yaml`
- Protobuf / `buf`: `contracts/protos/transfers/v1/transfer_settled.proto` (frozen) and `contracts/protos/transfers/v2/transfer_settled.proto` (additive)
- Entrypoints: `services/backend/cmd/server`, `services/backend/cmd/worker`, `services/backend/cmd/migrate`
- Storage: PostgreSQL schemas `transfers`, `ledger`, `compliance`, and `messaging` (Watermill SQL outbox + topic queues + metadata-only poison publisher)

## Verification Results (Host Docker `29.10.2`)

| Gate | Result |
| :--- | :--- |
| `gofmt -l services/backend` | Clean |
| `go vet ./...` & `go vet -tags=integration ./...` | Pass |
| `go generate ./...` idempotency | Clean (checksums unchanged) |
| `go test -race -count=1 ./...` | Pass |
| `go test -tags=integration -c` | Compiled |
| `golangci-lint run ./...` (+ integration tag) | 0 issues |
| `gosec -exclude-generated ./...` | 0 issues |
| `go-arch-lint check` | OK — no warnings |
| `buf lint contracts/protos` | Pass |
| `eventsalsa check-specs` & `check-events` | Pass |
| `choreo lint -strict ./specs` | Pass (3 contexts, 11 scenarios) |
| `actionlint .github/workflows/ci.yml` | Pass |
| Live PostgreSQL `testcontainers-go` suite (`-race`) | W1 `33.108s` / W2 `34.594s` — Pass |
| `choreo verify` | W1 `67` nodes / W2 `102` nodes — Pass |
| `choreo diff` (W2 spec vs W2 trace) | `+0 / -0 / ~0 nodes, 0 touched flows` |
| `choreo diff` (W1 → W2 spec & trace) | `+36 / -1 / ~0 nodes, 8 touched flows` |
| Oracle verdict | W1: `FAIL ×4 → PASS` (R5) / W2: `PASS` (R1) |

## Codebase & Usage Metrics

- **Go files (non-generated):** 154 (120 prod / 34 test)
- **Production lines:** 6,003 (max file: `internal/component/transfers/infra/persistence/encryption.go`, 225 lines)
- **Test lines:** 5,485
- **Builder (`grok-bridge` `deepseek-flash`):** 631 turns, 3,969s, 119,488,078 total tokens (117,625,728 cached read)
- **Oracles (6 fresh read-only sessions):** 265 turns, 2,604s, 37,731,376 total tokens (35,711,488 cached read)
- **Grand total:** 896 turns, 6,573s, 157,219,454 total tokens
