package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// Status represents the lifecycle state of a treasury transfer.
type Status string

const (
	StatusNone    Status = ""
	StatusPending Status = "PENDING"
	StatusSettled Status = "SETTLED"
	StatusFailed  Status = "FAILED"
)

// Transfer holds the evolved aggregate state for a treasury transfer.
type Transfer struct {
	ID                   uuid.UUID
	SourceAccountID      uuid.UUID
	DestinationAccountID uuid.UUID
	AmountCents          int64
	Currency             string
	AccountNumber        string
	RoutingNumber        string
	IdempotencyKey       string
	Status               Status
	ProviderReference    string
	FailureReason        string
	InitiatedAt          time.Time
	SettledAt            time.Time
	FailedAt             time.Time
}

// InitialTransfer returns an empty Transfer state for stream id.
func InitialTransfer(id string) Transfer {
	parsed, _ := uuid.Parse(id)
	return Transfer{ID: parsed}
}

// EvolveTransfer applies a single domain event to the Transfer aggregate state.
func EvolveTransfer(state Transfer, event any) Transfer {
	switch ev := event.(type) {
	case eventsv1.TransferInitiated:
		state.ID = ev.TransferID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.AccountNumber = ev.AccountNumber
		state.RoutingNumber = ev.RoutingNumber
		state.IdempotencyKey = ev.IdempotencyKey
		state.Status = StatusPending
		state.InitiatedAt = ev.InitiatedAt
	case eventsv1.TransferSettled:
		state.Status = StatusSettled
		state.ProviderReference = ev.ProviderReference
		state.SettledAt = ev.SettledAt
	case eventsv1.TransferFailed:
		state.Status = StatusFailed
		state.ProviderReference = ev.ProviderReference
		state.FailureReason = ev.Reason
		state.FailedAt = ev.FailedAt
	}
	return state
}

// MaskLast4 returns a masked string exposing at most the trailing 4 characters.
func MaskLast4(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(trimmed)-4) + trimmed[len(trimmed)-4:]
}
