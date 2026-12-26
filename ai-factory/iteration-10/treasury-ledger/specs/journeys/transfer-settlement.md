# Transfer Settlement Journey

Cross-context saga notes for the treasury transfer settlement workflow spanning `transfers` and `ledger`.

## SLAs & Compensation

1. On `TransferSettled`, the `transfers` transactional outbox commits all three messages atomically in one PostgreSQL transaction: `transfers.integration.transfer_settled.v1` (legacy contract), `transfers.integration.transfer_settled.v2` (upgraded contract with `external_settlement_ref`, `settlement_rail`, and `settlement_batch_id`), and the `NotifyCustomerOfSettlement` command.
2. Under normal load, `ledger` consumes `transfers.integration.transfer_settled.v1` and `transfers.integration.transfer_settled.v2` and posts `JournalEntryPosted` within 5 seconds of `TransferSettled`. For high-value settlements (`amount_minor >= 1_000_000`), `ledger` additionally dispatches `RequestComplianceReview` non-blockingly alongside standard ledger posting; `ComplianceOfficer` subsequently completes the review via `CompleteComplianceReview` (`approved` or `flagged`).
3. Under normal load, `transfers` dispatches `NotifyCustomerOfSettlement` and delivers the notification to `NotificationGateway` within 5 seconds of `TransferSettled`.
4. If a settled transfer is later disputed or settled in error, `FinanceController` compensates the ledger by issuing `ReverseJournalEntry` on `ledger`. Original `TransferSettled` and `JournalEntryPosted` facts remain immutable in event history.
5. Beneficiary banking details may be erased via `EraseTransferBankingDetails` only after the transfer reaches a terminal state (`Settled`, `Failed`, or `Cancelled`). Erasure in `transfers` has no impact on `ledger` because `ledger` stores no PII.
