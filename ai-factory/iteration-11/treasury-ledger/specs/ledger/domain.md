# Ledger Domain Rules

The `ledger` bounded context owns chart-of-accounts metadata, immutable balanced double-entry journal postings, and account balance read models.

## Account Rules

1. Each account is opened with a unique non-empty `code`, non-empty `name`, supported `currency` (`USD` or `EUR`), and `account_type` (`ASSET`, `LIABILITY`, `EQUITY`, `REVENUE`, or `EXPENSE`).
2. Duplicate account codes are rejected with `ErrDuplicateAccountCode`.
3. Newly opened accounts begin with a zero balance (`balance_cents = 0`).
4. Unsupported currencies are rejected with `ErrUnsupportedCurrency`, and invalid account types are rejected with `ErrInvalidAccountType`.

## Double-Entry Posting Rules

5. Every `JournalEntry` posted for a settled transfer contains one debit leg and one credit leg of identical positive amount (`amount_cents > 0`), guaranteeing `sum(debits) == sum(credits)` atomically inside a single aggregate transaction.
6. The debit account (`source_account_id` outflow) and credit account (`destination_account_id` inflow) MUST be distinct valid UUIDs.
7. Non-positive amounts are rejected with `ErrInvalidAmount`; identical debit and credit accounts are rejected with `ErrSameAccount`.
8. Settlement postings are idempotent per `transfer_id`: receiving a duplicate `transfers.integration.transfer_settled.v1` contract for an already-posted `transfer_id` returns an idempotent no-op without mutating balances or appending duplicate entries.
9. The `ledger` context does not store or process raw beneficiary account numbers or routing numbers; it references accounts solely by opaque UUIDs.

## Read Freshness

10. Both `account_balances` and `ledger_entries` projections are updated `inline` in the same PostgreSQL transaction as `AccountOpened` and `JournalEntryPosted`, so balances and journal histories reflect committed postings immediately.
11. For every `JournalEntryPosted`, `debit_account_id` decreases by `amount_cents` and `credit_account_id` increases by `amount_cents` in `account_balances`.
