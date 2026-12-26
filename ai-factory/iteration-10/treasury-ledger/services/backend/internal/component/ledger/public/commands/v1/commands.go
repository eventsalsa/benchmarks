package v1

import "time"

type PostSettlementEntry struct {
	EntryID              string
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderReference    string
	PostedAt             time.Time
}

type ReverseJournalEntry struct {
	EntryID    string
	Reason     string
	ReversedAt time.Time
}

type RequestComplianceReview struct {
	EntryID           string
	TransferID        string
	AmountMinor       int64
	Currency          string
	SettlementRail    string
	SettlementBatchID string
	RequestedAt       time.Time
}

type CompleteComplianceReview struct {
	EntryID     string
	Decision    string
	Notes       string
	CompletedAt time.Time
}
