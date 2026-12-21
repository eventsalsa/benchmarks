# Payouts Domain Rules

The `payouts` bounded context translates approved expenses into deterministic bank payouts, dispatches outbound transfer requests to `BankPayoutGateway`, processes signed asynchronous `BankWebhook` callbacks, and maintains the asynchronous `payout_ledger` read model.

## Queueing & Deterministic Identity

1. `ExpenseApprovedPolicy` translates `expenses.integration.expense_approved.v2` into a `QueuePayout` command with deterministic `payout_id = "payout-" + expense_id`, defaulting blank `cost_center` to `"GENERAL"`.
2. `QueuePayout` requires non-empty `payout_id`, `expense_id`, `submitter_id`, positive `amount_cents` (`> 0`), and a valid 3-letter uppercase ISO currency code; blank `cost_center` defaults to `"GENERAL"`; otherwise it is rejected as invalid payout.
3. Re-delivering `QueuePayout` for an already existing `payout_id` with identical `expense_id`, `submitter_id`, `amount_cents`, `currency`, and normalized `cost_center` is an idempotent no-op emitting zero events; re-delivering with conflicting attributes is rejected as invalid payout.
4. `PayoutQueued` v2 upcasts historical v1 events, defaulting blank `currency` to `"USD"` and blank `cost_center` to `"GENERAL"`.

## Outbound Bank Execution & Failure Handling

5. `BankPayoutPolicy` reacts to `PayoutQueued` and `PayoutRetried` by calling `BankPayoutGateway` over HTTP with header `Idempotency-Key` set to `payout_id`.
6. HTTP `400` or `422` responses from `BankPayoutGateway` represent permanent bank rejections: `BankPayoutPolicy` dispatches `FailPayout` with the bank refusal reason rather than retrying the reactor.
7. HTTP `5xx` or transport errors from `BankPayoutGateway` are classified as retryable failures; the consumer daemon retries up to the configured max retry budget and dead-letters exhausted events to the poison handler DLQ without advancing the checkpoint.
8. `FailPayout` requires an existing payout and a non-empty `reason`. Calling `FailPayout` on an already `FAILED` payout with the same `reason` is an idempotent no-op emitting zero events; calling `FailPayout` on a `SETTLED` payout (or `FAILED` with a different reason) is rejected as already terminal.

## Inbound Webhooks & Dual Retry Command

9. Inbound `BankWebhook` requests must pass HMAC-SHA256 signature verification (and timestamp freshness check within 5 minutes) at the HTTP delivery edge before translating into `RecordBankWebhook`.
10. `RecordBankWebhook` requires an existing payout, non-empty `webhook_id`, and status in `{"settled", "deferred", "failed"}`; `settled` requires non-empty `bank_reference`, while `deferred` and `failed` require non-empty `reason`.
11. Re-delivering a `webhook_id` already recorded on the payout (for `settled` and `deferred` callbacks) is an idempotent no-op emitting zero events. A non-duplicate webhook arriving for an already `SETTLED` payout is rejected as already settled.
12. `PayoutDeferred` triggers `PayoutRecoveryPolicy`, which automatically dispatches `RetryPayout` with `requested_by = "policy:payout-recovery"` (policy-dispatched path of the dual `RetryPayout` command).
13. `FinanceOps` may manually dispatch `RetryPayout` with `requested_by = "finance-ops:<actor_id>"` (actor-dispatched path of the dual `RetryPayout` command).
14. `RetryPayout` accepts only `FAILED` or `DEFERRED` payouts whose `attempt_count` is strictly below `3` (initial queue is attempt `1`; up to 2 retries allowed). Missing payouts, `QUEUED`/`SETTLED` payouts, and payouts with `attempt_count >= 3` are rejected.

## Read Model SLA

15. `payout_ledger` updates asynchronously via `consumer.TxProjection` (checkpoint committed atomically in the same PostgreSQL transaction as the upsert, starting from beginning `(0, 0)`), storing `cost_center` and providing eventual consistency with deterministic full-history replay.
