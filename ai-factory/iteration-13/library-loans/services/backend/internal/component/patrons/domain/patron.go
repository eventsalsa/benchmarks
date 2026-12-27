package domain

import (
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

// Patron status values.
const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
	StatusErased    = "erased"
)

// Patron holds the state of a library patron aggregate.
type Patron struct {
	PatronID         string
	MembershipNumber string
	FullName         string
	Email            string
	Phone            string
	Address          string
	Status           string
	SuspensionReason string
	RegisteredAt     time.Time
	UpdatedAt        time.Time
	Exists           bool
}

// InitialPatron returns an empty initial Patron aggregate state.
func InitialPatron(id string) Patron {
	return Patron{PatronID: id}
}

// EvolvePatron applies a domain event to a Patron aggregate state.
func EvolvePatron(s Patron, ev any) Patron {
	switch e := ev.(type) {
	case events.PatronRegistered:
		s.PatronID = e.PatronID
		s.MembershipNumber = e.MembershipNumber
		s.FullName = e.FullName
		s.Email = e.Email
		s.Phone = e.Phone
		s.Address = e.Address
		s.Status = StatusActive
		s.SuspensionReason = ""
		s.RegisteredAt = e.RegisteredAt
		s.UpdatedAt = e.RegisteredAt
		s.Exists = true
	case events.PatronContactUpdated:
		s.Email = e.Email
		s.Phone = e.Phone
		s.Address = e.Address
		s.UpdatedAt = e.UpdatedAt
	case events.PatronSuspended:
		s.Status = StatusSuspended
		s.SuspensionReason = e.Reason
		s.UpdatedAt = e.SuspendedAt
	case events.PatronReinstated:
		s.Status = StatusActive
		s.SuspensionReason = ""
		s.UpdatedAt = e.ReinstatedAt
	case events.PatronErased:
		s.Status = StatusErased
		s.Email = ""
		s.Phone = ""
		s.Address = ""
		s.SuspensionReason = ""
		s.UpdatedAt = e.ErasedAt
	}
	return s
}

// EventName returns the canonical domain event name matching patrons.choreo.
func EventName(ev any) string {
	switch ev.(type) {
	case events.PatronRegistered:
		return "PatronRegistered"
	case events.PatronContactUpdated:
		return "PatronContactUpdated"
	case events.PatronSuspended:
		return "PatronSuspended"
	case events.PatronReinstated:
		return "PatronReinstated"
	case events.PatronErased:
		return "PatronErased"
	default:
		return ""
	}
}
