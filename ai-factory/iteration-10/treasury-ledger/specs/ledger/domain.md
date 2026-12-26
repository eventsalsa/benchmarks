# Ledger Domain Specification

The `ledger` bounded context owns immutable double-entry journal postings triggered by settled treasury transfers, compensating reversals, and per-account balance projections.

## Business Rules

1. Every settled transfer contract is translated into a `PostSettlementEntry` command on `JournalEntry`: `transfers.integration.transfer_settled.v1` remains supported via `TransferSettled Inbound ACL` for backward compatibility, and `transfers.integration.transfer_settled.v2` is handled via `TransferSettled V2 Inbound ACL` mapping `external_settlement_ref` to `provider_reference` while preserving `settlement_rail` and `settlement_batch_id`. The journal entry ID is deterministically derived from `transfer_id` so duplicate or overlapping `v1`/`v2` deliveries target the same aggregate stream.
2. `PostSettlementEntry` requires a strictly positive `amount_minor` (`amount_minor > 0`), a supported uppercase 3-letter ISO-4217 `currency` (`USD`, `EUR`, or `GBP`), non-empty distinct `source_account_id` and `destination_account_id`, and non-empty `provider_reference`. Violating any constraint rejects the command.
3. Re-delivering `PostSettlementEntry` for a `JournalEntry` that is already `Posted` or `Reversed` is an idempotent no-op and emits no duplicate event.
4. Each `JournalEntryPosted` represents a balanced double-entry posting: `source_account_id` is debited by `amount_minor` and `destination_account_id` is credited by `amount_minor` in the same `currency`.
5. `ReverseJournalEntry` is initiated by `FinanceController`, requires a non-empty `reason`, and succeeds only when the `JournalEntry` is in `Posted` status. Reversing an already `Reversed` entry is an idempotent no-op when the reason matches and is rejected if the entry does not exist, the reason is empty, or the reason differs from the recorded reversal reason.
6. Each `JournalEntryReversed` represents a balanced compensating posting that reverses the original entry: `source_account_id` is credited by `amount_minor` and `destination_account_id` is debited by `amount_minor` in the same `currency`.
7. `account_balances` is updated synchronously inline inside the `JournalEntry` command transaction (strong read-after-write consistency for balance queries). For every `(account_id, currency)`, `net_balance_minor = total_credited_minor - total_debited_minor`.
8. `journal_entries` is updated asynchronously from `JournalEntry` events and reaches consistency within 5 seconds under normal load.
9. The `ledger` context never stores or processes beneficiary banking PII. It depends solely on the non-PII `transfers.integration.transfer_settled.v1` and `transfers.integration.transfer_settled.v2` published contracts.
10. High-value settlements (`amount_minor >= 1_000_000`, i.e., `>= 10,000.00` in major currency units) delivered via `transfers.integration.transfer_settled.v2` trigger `RequestComplianceReview` in addition to — never replacing — standard `PostSettlementEntry`. Standard settlements below the threshold never emit `ComplianceReviewRequested`.
11. `RequestComplianceReview` records `ComplianceReviewRequested` with `settlement_rail` and `settlement_batch_id`. Re-delivering `RequestComplianceReview` when a review is already `Pending` or `Completed` is an idempotent no-op.
12. `CompleteComplianceReview` is initiated by `ComplianceOfficer`, requires a valid `decision` (`approved` or `flagged`), and succeeds only when a compliance review is `Pending`. Repeating `CompleteComplianceReview` with the same `decision` is an idempotent no-op; conflicting decisions are rejected.
13. `compliance_reviews` is updated asynchronously from `ComplianceReviewRequested` and `ComplianceReviewCompleted` events and reaches consistency within 5 seconds under normal load.
