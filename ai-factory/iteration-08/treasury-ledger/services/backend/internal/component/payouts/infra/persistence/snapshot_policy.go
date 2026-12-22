package persistence

import "eventsalsa.dev/snapshot"

// SnapshotEveryNEvents is the number of committed Payout or PayoutAudit events between snapshots.
const SnapshotEveryNEvents int64 = 5

// NewSnapshotPolicy returns the snapshot policy used by payout adapters.
func NewSnapshotPolicy() snapshot.Policy {
	return snapshot.EveryNEvents(SnapshotEveryNEvents)
}
