package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

// ReturnAuditState is the current state of a return audit entry keyed by loan_id.
type ReturnAuditState struct {
	ID           string
	Exists       bool
	CopyID       string
	PatronID     string
	ReturnedAt   time.Time
	Condition    string
	OverdueDays  int64
	LateFeeCents int64
}

func InitialReturnAudit(id string) ReturnAuditState {
	return ReturnAuditState{ID: id}
}

func EvolveReturnAudit(state ReturnAuditState, event eventsv1.Event) ReturnAuditState {
	if ev, ok := event.(eventsv1.ReturnAuditRecorded); ok {
		state.Exists = true
		state.CopyID = ev.CopyID
		state.PatronID = ev.PatronID
		state.ReturnedAt = ev.ReturnedAt
		state.Condition = ev.Condition
		state.OverdueDays = ev.OverdueDays
		state.LateFeeCents = ev.LateFeeCents
	}
	return state
}
