package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

// PatronState is the current state of a patron aggregate.
type PatronState struct {
	ID                     string
	Registered             bool
	FullName               string
	Email                  string
	Phone                  string
	ContactErased          bool
	Suspended              bool
	SuspendedAt            time.Time
	SuspensionLateFeeCount int64
	SuspensionClearedAt    time.Time
	RegisteredAt           time.Time
	UpdatedAt              time.Time
}

func InitialPatron(id string) PatronState {
	return PatronState{ID: id}
}

func EvolvePatron(state PatronState, event eventsv1.Event) PatronState {
	switch ev := event.(type) {
	case eventsv1.PatronRegistered:
		state.Registered = true
		state.FullName = ev.FullName
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.RegisteredAt = ev.RegisteredAt
		state.UpdatedAt = ev.RegisteredAt
	case eventsv1.PatronContactUpdated:
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.UpdatedAt = ev.UpdatedAt
	case eventsv1.PatronContactErased:
		state.ContactErased = true
		state.Email = ""
		state.Phone = ""
		state.UpdatedAt = ev.ErasedAt
	case eventsv1.PatronSuspended:
		state.Suspended = true
		state.SuspendedAt = ev.SuspendedAt
		state.SuspensionLateFeeCount = ev.LateFeeCount
	case eventsv1.PatronSuspensionCleared:
		state.Suspended = false
		state.SuspendedAt = time.Time{}
		state.SuspensionLateFeeCount = 0
		state.SuspensionClearedAt = ev.ClearedAt
	}
	return state
}
