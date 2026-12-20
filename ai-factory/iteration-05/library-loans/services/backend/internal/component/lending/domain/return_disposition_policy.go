package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// EvaluateReturnDisposition maps a returned copy's condition to its disposition command (Rule 11).
func EvaluateReturnDisposition(ev eventsv1.LoanReturned) (any, error) {
	if _, err := parseTimestamp(ev.ReturnedAt); err != nil {
		return nil, ErrInvalidReturnCondition
	}
	switch strings.TrimSpace(ev.Condition) {
	case "good":
		return RestockCopy{
			CopyID:      ev.CopyID,
			LoanID:      ev.LoanID,
			RestockedAt: ev.ReturnedAt,
		}, nil
	case "damaged":
		return QuarantineDamagedCopy{
			CopyID:        ev.CopyID,
			LoanID:        ev.LoanID,
			Reason:        "damaged on return",
			QuarantinedAt: ev.ReturnedAt,
		}, nil
	default:
		return nil, ErrInvalidReturnCondition
	}
}
