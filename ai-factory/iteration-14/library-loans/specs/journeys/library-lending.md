# Library Lending Cross-Context Journeys

1. After a patron is registered (`patrons.RegisterPatron`) and a copy is registered (`catalog.RegisterCopy`), their non-PII eligibility and availability events propagate asynchronously to `loans` before checkout is allowed.
2. Checking out a copy (`loans.CheckoutCopy`) commits the loan and its outbound `loans.integration.copy_checked_out.v1` outbox record in a single PostgreSQL transaction, then asynchronously updates copy status in `catalog` and writes an audit record in `audit`.
3. Returning a copy (`loans.ReturnCopy`) commits the return and its outbound `loans.integration.copy_returned.v1` outbox record in a single PostgreSQL transaction. Three independent broker subscriptions fan out:
   - `audit` always records `copy_returned`.
   - `catalog` restocks intact copies or quarantines damaged copies.
   - `fines` assesses `$1.00 USD/day` late fees when `overdue_days > 0`.
4. When a copy is returned both damaged and overdue, `audit` records the return, `catalog` quarantines the copy, and `fines` assesses the late fee independently — failure or retry of one consumer never blocks or re-executes the others.
5. When a patron's cumulative unpaid (`open`) fines reach or exceed `$10.00 USD` (`1000` cents), `fines` emits `fines.integration.fine_assessed.v1` with the updated `total_unpaid_cents`, triggering `patrons.UnpaidFinesSuspensionPolicy` to suspend the patron automatically and publish `patrons.integration.patron_suspended.v1` to `loans`, blocking further checkouts until a `Manager` reinstates the patron or executes an explicit override (`OverrideSuspension`).
6. In end-to-end API flows, downstream read models (`catalog_copies`, `patron_fines`, `audit_records`, `patron_profiles`, and `loans.patron_eligibility`) are eventually consistent and polled within bounded retries (target under 10 seconds locally).
