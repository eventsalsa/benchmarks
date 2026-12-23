package domain

import eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"

// CopyDispositionCommand is the follow-up copy command selected for a return.
type CopyDispositionCommand struct {
	Restock    *RestockCopy
	Quarantine *QuarantineCopy
}

// CopyDispositionPolicy maps LoanReturned to exactly one copy disposition command.
func CopyDispositionPolicy(ev eventsv1.LoanReturned) CopyDispositionCommand {
	if ev.Condition == ConditionDamaged {
		return CopyDispositionCommand{Quarantine: &QuarantineCopy{
			CopyID:        ev.CopyID,
			LoanID:        ev.LoanID,
			QuarantinedAt: ev.ReturnedAt,
		}}
	}
	return CopyDispositionCommand{Restock: &RestockCopy{
		CopyID:      ev.CopyID,
		LoanID:      ev.LoanID,
		RestockedAt: ev.ReturnedAt,
	}}
}
