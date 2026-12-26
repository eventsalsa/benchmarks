package domain

import (
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

type Patron struct {
	ID               string
	FullName         string
	Email            string
	Phone            string
	Address          string
	Erased           bool
	Suspended        bool
	SuspensionReason string
	UnpaidCents      int64
	RegisteredAt     time.Time
	ErasedAt         time.Time
	Version          int64
}

func InitialPatron(id string) Patron {
	return Patron{ID: id}
}

func EvolvePatron(state Patron, event any) Patron {
	switch ev := event.(type) {
	case events.PatronRegistered:
		state.ID = ev.PatronID
		state.FullName = ev.FullName
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.Address = ev.Address
		state.Erased = false
		state.Version++
	case events.PatronContactUpdated:
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.Address = ev.Address
		state.Version++
	case events.PatronErased:
		state.Email = ""
		state.Phone = ""
		state.Address = ""
		state.Erased = true
		state.Version++
	case events.PatronSuspended:
		state.Suspended = true
		state.SuspensionReason = ev.Reason
		state.UnpaidCents = ev.UnpaidCents
		state.Version++
	case events.PatronSuspensionLifted:
		state.Suspended = false
		state.SuspensionReason = ""
		state.Version++
	}
	return state
}
