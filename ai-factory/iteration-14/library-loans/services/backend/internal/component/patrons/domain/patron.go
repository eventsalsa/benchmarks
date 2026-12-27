package domain

import (
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

// Status represents the lifecycle status of a Patron aggregate.
type Status string

const (
	StatusUnknown   Status = ""
	StatusActive    Status = "active"
	StatusSuspended Status = "suspended"
	StatusErased    Status = "erased"
)

// Patron is the pure state of the Patron aggregate.
type Patron struct {
	ID                 string
	FullName           string
	Email              string
	Phone              *string
	Address            *string
	Status             Status
	SuspensionReason   string
	LastOverrideReason *string
	LastOverriddenBy   *string
	LastOverriddenAt   *time.Time
	RegisteredAt       time.Time
	UpdatedAt          time.Time
}

// InitialPatron returns the empty initial state for a Patron aggregate.
func InitialPatron(id string) Patron {
	return Patron{ID: id}
}

// EvolvePatron applies a domain event to a Patron state without side effects.
func EvolvePatron(s Patron, ev any) Patron {
	switch e := ev.(type) {
	case eventsv1.PatronRegistered:
		s.ID = e.PatronID
		s.FullName = e.FullName
		s.Email = e.Email
		s.Phone = cloneStringPtr(e.Phone)
		s.Address = cloneStringPtr(e.Address)
		s.Status = StatusActive
		s.SuspensionReason = ""
		s.RegisteredAt = e.RegisteredAt.UTC()
		s.UpdatedAt = e.RegisteredAt.UTC()
	case eventsv1.PatronContactUpdated:
		s.FullName = e.FullName
		s.Email = e.Email
		s.Phone = cloneStringPtr(e.Phone)
		s.Address = cloneStringPtr(e.Address)
		s.UpdatedAt = e.UpdatedAt.UTC()
	case eventsv1.PatronSuspended:
		s.Status = StatusSuspended
		s.SuspensionReason = e.Reason
		s.UpdatedAt = e.SuspendedAt.UTC()
	case eventsv1.PatronReinstated:
		s.Status = StatusActive
		s.SuspensionReason = ""
		s.UpdatedAt = e.ReinstatedAt.UTC()
	case eventsv1.SuspensionOverridden:
		t := e.OverriddenAt.UTC()
		r := e.Reason
		by := e.OverriddenBy
		s.Status = StatusActive
		s.SuspensionReason = ""
		s.LastOverrideReason = &r
		s.LastOverriddenBy = &by
		s.LastOverriddenAt = &t
		s.UpdatedAt = t
	case eventsv1.PatronDataErased:
		s.Status = StatusErased
		s.Email = ""
		s.Phone = nil
		s.Address = nil
		s.SuspensionReason = ""
		s.UpdatedAt = e.ErasedAt.UTC()
	}
	return s
}

func cloneStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
