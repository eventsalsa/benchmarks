package events

type PatronSuspended struct {
	PatronID    string `json:"patron_id"`
	Reason      string `json:"reason"`
	UnpaidCents int64  `json:"unpaid_cents"`
}
