package persistence

const (
	// StreamTypeExpense is the event store stream type for Expense aggregates.
	StreamTypeExpense = "Expense"
	// EventsTable stores expense domain events.
	EventsTable = "expenses.events"
	// StreamHeadsTable tracks expense stream versions for optimistic concurrency.
	StreamHeadsTable = "expenses.stream_heads"
	// SnapshotsTable stores expense aggregate snapshots.
	SnapshotsTable = "expenses.snapshots"
	// ExpenseSummariesTable stores the inline expense read model.
	ExpenseSummariesTable = "expenses.expense_summaries"
)
