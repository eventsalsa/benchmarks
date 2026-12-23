# Compliance domain rules

1. A compliance review is requested only for a settlement v2 contract whose `amount_minor` is greater than or equal to the configured high-value threshold for its currency.
2. High-value thresholds are configured per currency in minor units. A currency without a configured threshold triggers no review.
3. Compliance threshold configuration is required at worker startup. Missing or malformed configuration fails startup.
4. Each high-value settlement creates at most one compliance review, keyed by `transfer_id`. Repeated settlement deliveries for an existing review are no-ops.
5. A new review starts in the `pending` state and records the transfer identifier, customer identifier, amount, currency, threshold, settlement time, and request time.
6. A review transitions only from `pending` to `approved` or `rejected`. Approved and rejected states are terminal and never reopen.
7. Recording a decision requires a non-empty reviewer identity, a non-empty reason of at most 1000 characters, and a decision of `approved` or `rejected`.
8. A duplicate decision with the same decision, reviewer identity, and reason is a no-op. A conflicting decision on a terminal review is rejected.
9. Recording a decision for a transfer with no compliance review is rejected.
10. Compliance review events, the `compliance_reviews` read model, and compliance API responses contain settlement metadata and decision audit attributes. They never contain banking details.
11. Compliance review is a post-settlement, non-blocking process. Standard ledger posting and customer notification continue unconditionally for every settlement, independent of compliance review outcomes.
12. `GET /v1/compliance/reviews/{transfer_id}` requires role `compliance_reader` or `compliance_reviewer`. `POST /v1/compliance/reviews/{transfer_id}/decision` requires role `compliance_reviewer`.
13. The decision reviewer identity is derived from the authenticated principal and never accepted from the request body.
14. A compliance review query for a transfer without a review returns not found.
15. The `compliance_reviews` read model is updated inline in the same PostgreSQL transaction as each compliance review event.
16. Compliance review storage records no banking details. Compliance consumer failures are retried and dead-lettered with metadata only.
