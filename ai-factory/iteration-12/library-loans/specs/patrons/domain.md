# Patrons Domain

1. A patron is identified by an opaque UUID `patron_id` and holds a non-empty `full_name` plus sensitive contact details (`email`, `phone`, `address`).
2. `RegisterPatron` trims and lowercases `email` for exact-match uniqueness enforcement via a nullable unique blind index (`email_bidx`); duplicate emails are rejected.
3. `RegisterPatron` rejects requests with an empty `full_name`, malformed/empty `email`, empty `phone`, or empty `address`.
4. `RegisterPatron` creates a subject-scoped erasable DEK for `patron_id` inside the write transaction and stores `email`, `phone`, and `address` strictly as ciphertext.
5. `UpdatePatronContact` requires an existing, non-erased patron; it encrypts the updated contact fields with the patron's active DEK and updates `email_bidx` atomically (rejecting duplicates).
6. `ErasePatron` is idempotent: erasing an already erased patron is a no-op emitting no event; erasing an active patron marks it erased, permanently destroys the patron's DEK, scrubs stored ciphertext and `email_bidx` to `NULL`, and invalidates cached keys post-commit.
7. Erased patrons cannot have their contact details updated (`patron erased` rejection).
8. `patron_directory` updates inline in the same transaction as each write and redacts erased contact fields to empty values on read.
9. A patron carries suspension state (`suspended`, `suspension_reason`, `unpaid_cents`).
10. `FineSuspensionPolicy` listens to `fines.integration.late_fee_assessed.v1` and, when the patron's total unpaid fines reach or exceed `1000` cents (`$10.00`), dispatches `SuspendPatron`.
11. `SuspendPatron` is idempotent for an already-suspended patron (no-op emitting no event) and rejects unknown or erased patrons.
12. `LiftPatronSuspension` is restricted exclusively to the `Manager` role; routine `Librarian` callers receive `403 Forbidden`. It requires an existing, non-erased, currently `suspended` patron and clears the suspension state, recording `lifted_by` and `reason`.
13. Published contracts `patrons.integration.patron_registered.v1` and `patrons.integration.patron_erased.v1` contain no plaintext PII (no email, phone, or address).
