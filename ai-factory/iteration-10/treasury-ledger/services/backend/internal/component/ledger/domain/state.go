package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

type Status string

const (
	StatusNone     Status = ""
	StatusPosted   Status = "posted"
	StatusReversed Status = "reversed"
)

type ComplianceStatus string

const (
	ComplianceStatusNone      ComplianceStatus = ""
	ComplianceStatusPending   ComplianceStatus = "pending"
	ComplianceStatusCompleted ComplianceStatus = "completed"
)

// HighValueSettlementThresholdMinor is the inclusive threshold (10,000.00 major units)
// above which settled transfers require an asynchronous compliance review in addition
// to standard ledger posting.
const HighValueSettlementThresholdMinor int64 = 1_000_000

type JournalEntry struct {
	ID                   uuid.UUID
	TransferID           uuid.UUID
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderReference    string
	Status               Status
	ReversalReason       string
	PostedAt             time.Time
	ReversedAt           time.Time
	ComplianceStatus     ComplianceStatus
	ComplianceDecision   string
	ComplianceNotes      string
	SettlementRail       string
	SettlementBatchID    string
	ComplianceRequested  time.Time
	ComplianceCompleted  time.Time
}

func InitialJournalEntry(id string) JournalEntry {
	parsed, _ := uuid.Parse(id)
	return JournalEntry{ID: parsed}
}

func EvolveJournalEntry(state JournalEntry, event any) JournalEntry {
	switch ev := event.(type) {
	case eventsv1.JournalEntryPosted:
		state.ID = ev.EntryID
		state.TransferID = ev.TransferID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		state.ProviderReference = ev.ProviderReference
		state.Status = StatusPosted
		state.PostedAt = ev.PostedAt
	case eventsv1.JournalEntryReversed:
		state.ReversalReason = ev.Reason
		state.Status = StatusReversed
		state.ReversedAt = ev.ReversedAt
	case eventsv1.ComplianceReviewRequested:
		state.ID = ev.EntryID
		state.TransferID = ev.TransferID
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		state.SettlementRail = ev.SettlementRail
		state.SettlementBatchID = ev.SettlementBatchID
		state.ComplianceStatus = ComplianceStatusPending
		state.ComplianceRequested = ev.RequestedAt
	case eventsv1.ComplianceReviewCompleted:
		state.ComplianceStatus = ComplianceStatusCompleted
		state.ComplianceDecision = ev.Decision
		state.ComplianceNotes = ev.Notes
		state.ComplianceCompleted = ev.CompletedAt
	}
	return state
}
