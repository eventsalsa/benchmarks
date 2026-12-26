# Journey: Return Damaged and Overdue Copy

## Flow & Consistency Notes

1. A librarian registers a patron (`patrons`), registers a book and adds a copy (`catalog`), and checks out the copy (`loans`).
2. The librarian returns the copy with `condition = "damaged"` and `returned_at` strictly after `due_at`.
3. `loans.ReturnCopy` commits atomically in a single transaction, writing both `CopyReturnedDamaged` and `LoanLateFeeIncurred` integration contracts into `infrastructure.outbox_messages`.
4. Downstream workers consume the published NATS JetStream contracts independently:
   - `catalog` quarantines the copy (`QuarantineCopy`, status `quarantined`).
   - `fines` assesses the late fee (`AssessLateFee`, status `unpaid`).
   - `audit` records both `ReturnAuditRecorded` (`condition = "damaged"`) and `LateFeeAuditRecorded`.
5. Eventual consistency SLA: under normal local/CI operation, all downstream projections reflect committed returns within 5 seconds.
