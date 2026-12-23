# Transfers domain rules

1. A transfer is created by an authenticated customer with a positive integer `amount_minor`, a three-letter uppercase ASCII `currency`, and complete source and destination banking details.
2. Banking details are the source account holder, source account number, source bank code, destination account holder, destination account number, and destination bank code. Each is required and has bounded length.
3. A newly created transfer is in the `pending` state and emits `TransferCreated v1`.
4. A transfer moves from `pending` to `processing` when the payment provider reports `transfer.processing`.
5. A transfer moves from `pending` or `processing` to `settled` when the payment provider reports `transfer.settled`.
6. A transfer moves from `pending` or `processing` to `failed` when the payment provider reports `transfer.failed` with a non-empty failure code.
7. A provider callback requires a known transfer and a non-empty provider reference.
8. The `settled` and `failed` states are terminal. Later duplicate, stale, or conflicting provider callbacks are acknowledged as no-ops and emit no events.
9. Duplicate processing callbacks while `processing`, or processing callbacks after a terminal state, are acknowledged as no-ops and emit no events.
10. The payment provider submission policy runs after `TransferCreated` and submits the transfer with idempotency key equal to `transfer_id`.
11. Settlement of a transfer triggers ledger posting and customer notification through one atomic outbox transaction.
12. The customer notification trigger carries the transfer identifier, customer identifier, amount, currency, settlement time, and template name. It never carries banking details.
13. Customer notification delivery uses `Idempotency-Key: transfer_id` and retries transient failures before dead-lettering.
14. Full banking details are encrypted at rest in events and snapshots. Projections and API responses expose masked account last-four values only.
15. The `transfer_summaries` read model is updated inline in the same PostgreSQL transaction as every transfer event.
16. The `Transfer` aggregate writes a snapshot every 2 events. Snapshots are compressed and encrypted with the transfer data-encryption key.
17. A provider callback that names an unknown transfer returns not found and emits no events.
18. Banking-detail validation rejects missing or whitespace-only values, account holders over 200 characters, account numbers over 64 characters, and bank codes over 32 characters.
19. Unsupported payment-provider event types, missing callback identifiers, and non-positive timestamps are rejected at the delivery edge before command dispatch.
20. Creating a transfer for an already-created transfer stream is rejected with `ErrTransferAlreadyExists`.
21. A provider callback carrying an unsupported provider status is rejected with `ErrInvalidProviderStatus`.
22. Settlement fan-out publishes the frozen v1 settlement contract, the v2 settlement contract, and the customer notification trigger atomically in one outbox transaction with its consumer checkpoint.
23. The v2 settlement contract carries `transfer_id`, `customer_id`, `debit_account`, `credit_account`, `amount_minor`, `currency`, `provider_reference`, `provider_event_id`, and `settled_at`. It never carries banking details.
24. The ledger remains subscribed to the frozen v1 settlement contract. The compliance context subscribes independently to the v2 settlement contract. Both contracts remain published for every settlement.
