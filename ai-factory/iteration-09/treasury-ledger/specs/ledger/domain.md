# Ledger domain rules

1. A ledger posting is created from a settled-transfer contract for exactly one `transfer_id`.
2. Posting requires a positive `amount_minor`, a three-letter uppercase ASCII `currency`, non-empty debit and credit account identifiers, and distinct debit and credit accounts.
3. A ledger posting is idempotent by `transfer_id`. A repeated `PostSettlement` for an already posted transfer is a no-op and emits no events.
4. A successful posting emits `SettlementPosted v1` containing the transfer identifier, debit account, credit account, amount, currency, settlement time, and posting time.
5. The debit account for a settled transfer is `customer_funds:<customer_id>`.
6. The credit account for a settled transfer is `settlement_clearing:<currency>`.
7. Each posting updates the inline `ledger_postings` projection in the same transaction as the event.
8. Each posting updates the inline `account_balances` projection keyed by `(account_id, currency)` in the same transaction as the event.
9. Posting increases the debit account's `debit_total_minor` by the posting amount and the credit account's `credit_total_minor` by the posting amount.
10. An account balance is `balance_minor = debit_total_minor - credit_total_minor`.
11. The `JournalEntry` aggregate writes a snapshot after every event because each posting is terminal.
12. Ledger posting read models are eventually consistent with transfer settlement because the inbound contract is delivered asynchronously.
13. Ledger posting queries and balance queries require an authenticated principal with role `ledger_reader`.
14. A posting query for a transfer that has no posting returns not found.
15. Posting requires a non-empty `transfer_id` that matches the `JournalEntry` stream identifier; otherwise `PostSettlement` is rejected with `ErrInvalidTransferID`.
