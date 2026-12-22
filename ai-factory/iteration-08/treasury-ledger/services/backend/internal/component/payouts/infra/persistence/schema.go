package persistence

const (
	// StreamTypePayout is the event store stream type for Payout aggregates.
	StreamTypePayout = "Payout"
	// StreamTypePayoutAudit is the event store stream type for PayoutAudit aggregates.
	StreamTypePayoutAudit = "PayoutAudit"
	// EventsTable stores payout domain events.
	EventsTable = "payouts.events"
	// StreamHeadsTable tracks payout stream versions for optimistic concurrency.
	StreamHeadsTable = "payouts.stream_heads"
	// SnapshotsTable stores payout aggregate snapshots.
	SnapshotsTable = "payouts.snapshots"
	// PayoutLedgerTable stores the async payout ledger read model.
	PayoutLedgerTable = "payouts.payout_ledger"
)
