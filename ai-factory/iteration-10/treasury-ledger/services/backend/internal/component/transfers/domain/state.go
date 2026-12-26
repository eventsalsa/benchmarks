package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

type Status string

const (
	StatusNone      Status = ""
	StatusInitiated Status = "initiated"
	StatusSubmitted Status = "submitted"
	StatusSettled   Status = "settled"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

type Transfer struct {
	ID                       uuid.UUID
	CustomerID               uuid.UUID
	SourceAccountID          string
	DestinationAccountID     string
	AmountMinor              int64
	Currency                 string
	BeneficiaryName          string
	BeneficiaryAccountNumber string
	BeneficiaryRoutingNumber string
	IdempotencyKey           string
	ProviderReference        string
	SettlementRail           string
	SettlementBatchID        string
	Status                   Status
	FailureReason            string
	CancelReason             string
	BankingDetailsErased     bool
	SettlementNotified       bool
	InitiatedAt              time.Time
	SubmittedAt              time.Time
	SettledAt                time.Time
	FailedAt                 time.Time
	CancelledAt              time.Time
	ErasedAt                 time.Time
}

func (t Transfer) IsTerminal() bool {
	return t.Status == StatusSettled || t.Status == StatusFailed || t.Status == StatusCancelled
}

func InitialTransfer(id string) Transfer {
	parsed, _ := uuid.Parse(id)
	return Transfer{ID: parsed}
}

func EvolveTransfer(state Transfer, event any) Transfer {
	switch ev := event.(type) {
	case eventsv1.TransferInitiated:
		state.ID = ev.TransferID
		state.CustomerID = ev.CustomerID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		state.BeneficiaryName = ev.BeneficiaryName
		state.BeneficiaryAccountNumber = ev.BeneficiaryAccountNumber
		state.BeneficiaryRoutingNumber = ev.BeneficiaryRoutingNumber
		state.IdempotencyKey = ev.IdempotencyKey
		state.Status = StatusInitiated
		state.InitiatedAt = ev.InitiatedAt
	case eventsv1.TransferSubmitted:
		state.ProviderReference = ev.ProviderReference
		state.Status = StatusSubmitted
		state.SubmittedAt = ev.SubmittedAt
	case eventsv1.TransferSettled:
		state.ProviderReference = ev.ProviderReference
		state.SettlementRail = "WIRE"
		state.SettlementBatchID = "legacy-v1"
		state.Status = StatusSettled
		state.SettledAt = ev.SettledAt
	case eventsv2.TransferSettled:
		state.ProviderReference = ev.ProviderReference
		state.SettlementRail = ev.SettlementRail
		state.SettlementBatchID = ev.SettlementBatchID
		state.Status = StatusSettled
		state.SettledAt = ev.SettledAt
	case eventsv1.TransferFailed:
		state.FailureReason = ev.Reason
		state.Status = StatusFailed
		state.FailedAt = ev.FailedAt
	case eventsv1.TransferCancelled:
		state.CancelReason = ev.Reason
		state.Status = StatusCancelled
		state.CancelledAt = ev.CancelledAt
	case eventsv1.TransferBankingDetailsErased:
		state.BeneficiaryName = ""
		state.BeneficiaryAccountNumber = ""
		state.BeneficiaryRoutingNumber = ""
		state.BankingDetailsErased = true
		state.ErasedAt = ev.ErasedAt
	case eventsv1.TransferNotificationDispatched:
		if ev.NotificationKind == "transfer_settled" {
			state.SettlementNotified = true
		}
	}
	return state
}
