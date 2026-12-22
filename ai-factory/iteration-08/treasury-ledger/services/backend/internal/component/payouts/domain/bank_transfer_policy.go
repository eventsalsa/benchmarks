package domain

import eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"

// BankTransferStatus classifies a bank gateway response.
type BankTransferStatus string

const (
	BankTransferAccepted BankTransferStatus = "accepted"
	BankTransferRejected BankTransferStatus = "rejected"
)

// BankTransferOutcome is the anti-corruption representation of a bank gateway result.
type BankTransferOutcome struct {
	Status      BankTransferStatus
	ExternalRef string
	FailureCode string
	Reason      string
}

// BankTransferPolicy maps a prepared payout submission result into a RecordBankSubmissionOutcome command.
type BankTransferPolicy struct{}

// OnBankTransferResult derives the outcome command for the prepared payout.
func (BankTransferPolicy) OnBankTransferResult(
	event eventsv1.PayoutSubmissionPrepared,
	outcome BankTransferOutcome,
	occurredAt string,
) RecordBankSubmissionOutcome {
	if outcome.Status == BankTransferAccepted {
		return RecordBankSubmissionOutcome{
			PayoutID:    event.PayoutID,
			Succeeded:   true,
			ExternalRef: outcome.ExternalRef,
			OccurredAt:  occurredAt,
		}
	}
	return RecordBankSubmissionOutcome{
		PayoutID:    event.PayoutID,
		Succeeded:   false,
		FailureCode: outcome.FailureCode,
		Reason:      outcome.Reason,
		OccurredAt:  occurredAt,
	}
}
