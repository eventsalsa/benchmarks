package domain

import "time"

type BankPayoutRequest struct {
	ReimbursementID string
	ExpenseID       string
	EmployeeID      string
	Currency        string
	AmountCents     int64
}

type BankPayoutResult struct {
	BankReference string
	Declined      bool
	FailureReason string
}

type PayoutOutcome struct {
	ReimbursementID string
	BankReference   string
	FailureReason   string
	OccurredAt      time.Time
}

func PayoutSucceededFromOutcome(outcome PayoutOutcome) MarkPayoutSucceeded {
	return MarkPayoutSucceeded{
		ReimbursementID: outcome.ReimbursementID,
		BankReference:   outcome.BankReference,
		SettledAt:       outcome.OccurredAt,
	}
}

func PayoutFailedFromOutcome(outcome PayoutOutcome) MarkPayoutFailed {
	return MarkPayoutFailed{
		ReimbursementID: outcome.ReimbursementID,
		FailureReason:   outcome.FailureReason,
		FailedAt:        outcome.OccurredAt,
	}
}
