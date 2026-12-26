# Patrons Bounded Context

## Rules

1. A patron is identified by an opaque UUID `patron_id` with lifecycle statuses `active`, `suspended`, and `erased`.
2. `RegisterPatron` requires a non-empty `full_name` and a valid non-empty `email`. Email uniqueness is enforced across active and suspended patrons using a canonicalized (`trim` + `lowercase`) HMAC blind index.
3. Sensitive contact fields (`email`, `phone`, `address`) are encrypted per patron using an erasable subject-scoped DEK. Plaintext contact details must never be stored in PostgreSQL, written to outbox or broker messages, or emitted in logs.
4. `UpdatePatronContact` rejects erased patrons and duplicate emails belonging to a different patron.
5. `SuspendPatron` transitions an `active` patron to `suspended` with a non-empty reason; suspending an already suspended or erased patron is rejected.
6. `ReactivatePatron` transitions a `suspended` patron back to `active`; reactivating an active or erased patron is rejected.
7. `ErasePatron` transitions a non-erased patron to `erased`, destroys the patron's encryption key, scrubs stored contact ciphertext and blind index to `NULL`, and rejects repeat erasure calls.
8. Published integration contracts carry only opaque `patron_id`, status, and timestamps—never `email`, `phone`, or `address`.
9. The `patron_directory` read model is updated inline in the same transaction as the aggregate write and returns redacted empty strings for contact fields after erasure.
