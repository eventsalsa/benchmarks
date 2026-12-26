# Copy Return Journey

1. When a patron returns a copy, `lending.ReturnCopy` commits the return state and writes `lending.integration.copy_returned.v1` atomically to the transactional SQL outbox.
2. The Watermill forwarder relays the event to NATS JetStream, where three bounded contexts react independently:
   - `audit` always records a return audit entry.
   - `catalog` restocks the copy when `damaged == false` or quarantines it when `damaged == true`.
   - `fines` assesses a late fee when `overdue_days > 0`.
3. When a copy is both damaged and overdue, both `catalog` quarantine and `fines` late fee assessment run alongside the `audit` entry.
4. All three downstream subscribers are idempotent by `loan_id` / `copy_id` state so NATS JetStream redeliveries do not duplicate audit entries or fines.
5. Target end-to-end propagation SLA in local/E2E Compose is under 2 seconds from `POST /loans/{id}/return` returning success.
