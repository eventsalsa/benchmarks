package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// AssessLateFee charges a computed late fee to a patron account.
type AssessLateFee struct {
	PatronID   string
	LoanID     string
	CopyID     string
	LateDays   int64
	FeeCents   int64
	AssessedAt string
}

// DecideAssessLateFee validates the assessment, enforces loan-level idempotency,
// and emits LateFeeAssessed for a new loan.
func DecideAssessLateFee(state PatronAccountState, cmd AssessLateFee) ([]eventsv1.Event, error) {
	if err := validatePatronID(cmd.PatronID); err != nil {
		return nil, err
	}
	if err := validateLoanID(cmd.LoanID); err != nil {
		return nil, err
	}
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if cmd.LateDays < 1 {
		return nil, ErrInvalidLateDays
	}
	if cmd.FeeCents < 1 || cmd.FeeCents > 2500 {
		return nil, ErrInvalidFeeAmount
	}
	if _, assessed := state.AssessedLoans[cmd.LoanID]; assessed {
		return nil, nil
	}
	return []eventsv1.Event{
		eventsv1.LateFeeAssessed{
			PatronID:   cmd.PatronID,
			LoanID:     cmd.LoanID,
			CopyID:     cmd.CopyID,
			LateDays:   cmd.LateDays,
			FeeCents:   cmd.FeeCents,
			AssessedAt: cmd.AssessedAt,
		},
	}, nil
}
