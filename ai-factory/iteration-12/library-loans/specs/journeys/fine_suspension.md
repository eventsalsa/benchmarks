# Fine Threshold Suspension Journey

1. When an overdue copy is returned, `lending.ReturnCopy` publishes `lending.integration.copy_returned.v1` via the transactional SQL outbox.
2. `fines.LateFeePolicy` assesses the late fee and publishes `fines.integration.late_fee_assessed.v1` via the transactional SQL outbox.
3. `patrons.FineSuspensionPolicy` checks the patron's total unpaid fines via the `fines` query bus; when total unpaid fines are `>= 1000` cents (`$10.00`), it dispatches `patrons.SuspendPatron` (idempotent if already suspended).
4. While suspended, new `lending.CheckoutCopy` requests for that patron are rejected with `409 Conflict` without disclosing internal error details.
5. Only a `Manager` caller may invoke `POST /patrons/{id}/suspension/lift` (`LiftPatronSuspension`) to lift/override a suspension; routine `Librarian` callers receive `403 Forbidden`.
6. Target end-to-end suspension propagation SLA in local/E2E Compose is under 3 seconds from the overdue return that crosses `$10.00`.
