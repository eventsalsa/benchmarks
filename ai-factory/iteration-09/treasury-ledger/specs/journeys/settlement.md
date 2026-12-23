# Settlement journey

1. When a payment provider reports a settled transfer, the transfers `SettlementFanout` transaction durably enqueues the frozen v1 settlement contract, the v2 settlement contract, and the customer notification trigger together with its checkpoint.
2. A crash before that transaction commits replays the settlement event from the checkpoint and creates all three triggers together.
3. Ledger posting and customer notification execute independently with at-least-once delivery, retry, and dead-letter handling. The ledger remains subscribed to v1 and posts every settlement.
4. Ledger posting is idempotent by transfer identifier, and notification delivery is idempotent at the receiver by `Idempotency-Key: transfer_id`.
5. The compliance context consumes v2 independently. High-value settlements open a compliance review; low-value settlements create no review.
6. Compliance review runs after settlement and never gates ledger posting or customer notification. Failures in any downstream consumer do not remove or roll back the other durable triggers.
