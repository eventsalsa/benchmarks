package v1

import "time"

type GetAccountBalances struct {
	AccountID string
}

type ListJournalEntries struct {
	TransferID string
	AccountID  string
	Limit      int
}

type ListComplianceReviews struct {
	TransferID string
	Status     string
	Limit      int
}

type ComplianceReviewSummary struct {
	EntryID           string
	TransferID        string
	AmountMinor       int64
	Currency          string
	SettlementRail    string
	SettlementBatchID string
	Status            string
	DecisionNotes     string
	RequestedAt       time.Time
	CompletedAt       *time.Time
	UpdatedAt         time.Time
}

type AccountBalance struct {
	AccountID          string
	Currency           string
	TotalDebitedMinor  int64
	TotalCreditedMinor int64
	NetBalanceMinor    int64
	UpdatedAt          time.Time
}

type JournalEntrySummary struct {
	EntryID              string
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderReference    string
	Status               string
	ReversalReason       string
	PostedAt             time.Time
	ReversedAt           *time.Time
	UpdatedAt            time.Time
}
