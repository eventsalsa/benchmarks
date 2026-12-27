# Patrons Bounded Context

1. The `patrons` context owns patron identity, membership status (`active`, `suspended`, `erased`), and sensitive contact details (`email`, `phone`, `address`).
2. `full_name`, `membership_number`, and a non-empty valid `email` are required when registering a patron; `phone` and `address` are non-empty trimmed strings when provided (required on registration, replaceable on update).
3. `membership_number` and normalized lowercase `email` (matched via blind index) are unique across non-erased patrons; duplicates are rejected.
4. `email`, `phone`, and `address` are subject-scoped erasable PII (`@encrypt(erasable)`) keyed by `patron_id`. They never appear in plaintext in database columns, outboxes, broker messages, or logs.
5. Published integration contracts (`patrons.integration.*`) carry only `patron_id`, `membership_number`, status metadata, and timestamps — never contact PII.
6. Registering a patron initializes the subject DEK once. Updating contact details uses only the active subject DEK and never resurrects a destroyed key.
7. Suspending an active patron transitions status to `suspended` and requires a non-empty `reason`; suspending an already suspended or erased patron is rejected.
8. Reinstating a suspended patron transitions status back to `active`; reinstating a non-suspended or erased patron is rejected.
9. Erasing a patron is irreversible: it transitions status to `erased`, destroys the patron's subject DEK with a permanent tombstone, scrubs live contact columns and `email_bidx` to SQL `NULL`, scrubs any DLQ entries for the subject, and publishes `patrons.integration.patron_erased.v1`.
10. Read queries return `patron_summaries` with decrypted contact fields only for authorized `librarian` callers or the owning `patron` caller (erased patrons return redacted empty contact values and `status: "erased"`).
11. Listing and lookup reads target < 200ms p95 from the inline `patron_summaries` projection.
