package persistence

import "eventsalsa.dev/snapshot"

// SnapshotEveryNEvents is the number of committed Expense events between snapshots.
const SnapshotEveryNEvents int64 = 5

// NewSnapshotPolicy returns the snapshot policy used by the Expense adapter.
func NewSnapshotPolicy() snapshot.Policy {
	return snapshot.EveryNEvents(SnapshotEveryNEvents)
}
