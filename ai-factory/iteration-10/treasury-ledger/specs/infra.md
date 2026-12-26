# System Infrastructure Overrides

1. **Repository layout:** Monolith-first layout under `services/backend/` (`internal/component/{transfers,ledger}/{domain,public,infra}`, `internal/delivery/`, `internal/bootstrap/`, `internal/shared/`), shared OpenAPI/Protobuf contracts under `contracts/`, container compose under `infra/`, and Venom E2E API test suite under `testing/e2e/api/`.
2. **Process topology:** Two runnable Go entrypoints wired through `internal/bootstrap/`:
   - `cmd/server`: OpenAPI/`ogen` REST API, operator bearer auth, signed payment-provider webhook handler, and health/readiness endpoints (`/healthz`, `/readyz`).
   - `cmd/worker`: Runs the `transfers` and `ledger` `consumer.Daemon` instances, the `watermill-sql/v4` `forwarder.Forwarder`, and Watermill consumer routers.
3. **Message broker:** NATS JetStream (`github.com/ThreeDotsLabs/watermill-nats/v2`) for all cross-context integration contracts (`transfers.integration.transfer_settled.v1`, `transfers.integration.transfer_settled.v2`) and internal outbox-forwarded commands (`transfers.command.notify_customer_of_settlement.v1`). Durable poison/DLQ messages are routed to a NATS subject `eventsalsa.poison` with ciphertext preserved (or metadata-only if non-encrypted).
4. **PostgreSQL & connection pooling:**
   - Single PostgreSQL 16+ database with isolated schemas: `infrastructure` (`encryption_keys`, `encryption_keys_tombstones`, `outbox_messages`, `outbox_offsets`), `transfers` (`events`, `stream_heads`, `snapshots`, `consumer_*`, `transfer_summaries`, `transfer_audit_log`, `transfer_idempotency_keys`), and `ledger` (`events`, `stream_heads`, `snapshots`, `consumer_*`, `account_balances`, `account_balance_entries`, `journal_entries`, `compliance_reviews`).
   - `pgxpool` sizing follows `>= NumDaemons * (1 + maxConcurrentHandlers) + Headroom` (default `MaxConns: 25` for worker, `20` for server). `idle_in_transaction_session_timeout = '30s'`.
   - `outbox_messages` is unpartitioned by default (`BYTEA` payload, `JSON` metadata). Partitioning/retention is deferred until expected volume warrants daily `created_at` range partitions.
5. **Transport authentication & authorization:**
   - Operator REST endpoints require `Authorization: Bearer <token>` verified via `ogen` `SecurityHandler` with explicit operation-to-role mapping (`treasury_operator` for transfer writes/erasure/reads, `finance_controller` for ledger reversal and reads, `compliance_officer` for completing compliance reviews and ledger reads, `auditor` for read-only endpoints). Unauthenticated requests return `401 Unauthorized`; unauthorized roles return `403 Forbidden`. All bearer tokens (`OPERATOR_BEARER_TOKEN`, `CONTROLLER_BEARER_TOKEN`, `COMPLIANCE_OFFICER_BEARER_TOKEN`, `AUDITOR_BEARER_TOKEN`) fail closed when unset.
   - Webhook endpoint `POST /webhooks/payment-provider` verifies HMAC-SHA256 signature and timestamp skew before dispatching to `command.Bus`.
6. **Watermill router middleware order (per consumer handler, never global around `forwarder`):**
   - `PoisonQueueWithFilter` -> bounded `Retry` (exempting `context.Canceled`, `context.DeadlineExceeded`, `failure.IsPermanent`, `command.IsRejected`) -> `Recoverer` -> handler (current broker topics are non-PII with `MetaEncryption: none`; add `SkipDestroyed`/`Decrypt` inside `Recoverer` if encrypted queued messages are introduced).
7. **Verification stack:**
   - Unit & pure-domain `spectest` suites (`go test -race -count=1 ./...`).
   - Live PostgreSQL integration suite under `services/backend/integration_test/` (`//go:build integration`, `testcontainers-go/modules/postgres`).
   - Live containerized stack (`infra/docker-compose.yml`: PostgreSQL, NATS JetStream, mock provider/notification stub, `server`, `worker`) tested end-to-end by Venom under `testing/e2e/api/`.
