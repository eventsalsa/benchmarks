# Compliance infrastructure parameters

1. Compliance event streams, stream heads, snapshots, and the `compliance_reviews` read model live in the `compliance` PostgreSQL schema.
2. `ComplianceReview` aggregates use event sourcing through `eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, and `cqrspostgres` with a snapshot every 2 events.
3. The compliance inbound subscriber consumes `transfers.integration.transfer_settled.v2` through a Watermill topic subscriber with consumer group `compliance.transfer_settled` and isolated queue tables `messaging.messages_transfers_integration_transfer_settled_v2` and `messaging.offsets_transfers_integration_transfer_settled_v2`.
4. The compliance subscriber validates the v2 contract, applies the per-currency high-value threshold policy, and translates qualifying contracts into `RequestComplianceReview` through the inbound ACL.
5. Compliance delivery uses the shared retry policy of up to 5 total attempts and metadata-only poison handling. Compliance failures never block ledger posting or customer notifications.
6. `COMPLIANCE_REVIEW_THRESHOLDS` contains comma-separated `CURRENCY:MINOR_UNITS` entries such as `USD:1000000,EUR:1000000`. Worker startup fails when the variable is missing or malformed; absent currency entries trigger no review.
7. Compliance review delivery uses the authenticated REST endpoints `GET /v1/compliance/reviews/{transfer_id}` and `POST /v1/compliance/reviews/{transfer_id}/decision` in `cmd/server`.
