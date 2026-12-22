package queries

// ListLateFees is the query that lists every assessed late fee.
type ListLateFees struct{}

// ListLateFeesResult is the result of ListLateFees.
type ListLateFeesResult struct {
	Fees []LateFeeEntry
}
