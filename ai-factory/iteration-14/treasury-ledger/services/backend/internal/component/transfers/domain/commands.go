package domain

import "time"

// Settlement outcome constants matching the RecordSettlementCallback contract.
const (
	SettlementOutcomeSettled = "settled"
	SettlementOutcomeFailed  = "failed"
)

// InitiateTransfer requests creation of a new treasury transfer.
type InitiateTransfer struct {
	TransferID               string
	SourceAccountID          string
	DestinationAccountID     string
	DestinationAccountNumber string
	DestinationRoutingNumber string
	AmountMinor              int64
	Currency                 string
	IdempotencyKey           string
	InitiatedBy              string
	InitiatedAt              time.Time
}

// ApproveTransfer approves a pending_approval high-value transfer.
type ApproveTransfer struct {
	TransferID string
	ApprovedBy string
	Reason     string
	ApprovedAt time.Time
}

// RejectTransfer terminally rejects a pending_approval high-value transfer.
type RejectTransfer struct {
	TransferID string
	RejectedBy string
	Reason     string
	RejectedAt time.Time
}

// RecordSettlementCallback applies a verified payment-provider webhook outcome.
type RecordSettlementCallback struct {
	TransferID  string
	Outcome     string
	AmountMinor int64
	Currency    string
	ProviderRef string
	ReasonCode  string
	OccurredAt  time.Time
}

// CancelTransfer cancels a pending transfer prior to settlement.
type CancelTransfer struct {
	TransferID  string
	CancelledBy string
	Reason      string
	CancelledAt time.Time
}

// ConfirmLedgerPosting confirms that ledger committed the balancing entry for a settled transfer.
type ConfirmLedgerPosting struct {
	TransferID     string
	JournalEntryID string
	AmountMinor    int64
	Currency       string
	ConfirmedAt    time.Time
}

// ReverseTransfer initiates reversal of a completed settled transfer.
type ReverseTransfer struct {
	TransferID string
	ReversedBy string
	Reason     string
	ReversedAt time.Time
}

// ConfirmTransferReversal confirms that ledger committed the reversing counter-entry.
type ConfirmTransferReversal struct {
	TransferID             string
	ReversalJournalEntryID string
	AmountMinor            int64
	Currency               string
	ConfirmedAt            time.Time
}

// EraseBankDetails requests crypto-shredding of a transfer's erasable bank details.
type EraseBankDetails struct {
	TransferID string
	ErasedBy   string
	ErasedAt   time.Time
}
