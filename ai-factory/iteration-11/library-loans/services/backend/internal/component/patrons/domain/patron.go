package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

type Status string

const (
	StatusActive    Status = "active"
	StatusSuspended Status = "suspended"
	StatusErased    Status = "erased"
)

type Event interface {
	EventType() string
}

type Patron struct {
	ID               string
	FullName         string
	Status           Status
	Email            string
	Phone            string
	Address          string
	SuspensionReason string
	Version          int64
	RegisteredAt     time.Time
	UpdatedAt        time.Time
	ErasedAt         *time.Time
}

func InitialPatron(id string) Patron {
	return Patron{ID: id}
}

func EvolvePatron(state Patron, ev Event) Patron {
	switch e := ev.(type) {
	case eventsv1.PatronRegistered:
		state.ID = e.PatronID
		state.FullName = e.FullName
		state.Email = e.Email
		state.Phone = e.Phone
		state.Address = e.Address
		state.Status = StatusActive
		state.RegisteredAt = e.RegisteredAt
		state.UpdatedAt = e.RegisteredAt
	case eventsv1.PatronContactUpdated:
		state.Email = e.Email
		state.Phone = e.Phone
		state.Address = e.Address
		state.UpdatedAt = e.UpdatedAt
	case eventsv1.PatronSuspended:
		state.Status = StatusSuspended
		state.SuspensionReason = e.Reason
		state.UpdatedAt = e.SuspendedAt
	case eventsv1.PatronReactivated:
		state.Status = StatusActive
		state.SuspensionReason = ""
		state.UpdatedAt = e.ReactivatedAt
	case eventsv1.PatronErased:
		state.Status = StatusErased
		state.Email = ""
		state.Phone = ""
		state.Address = ""
		state.SuspensionReason = ""
		t := e.ErasedAt
		state.ErasedAt = &t
		state.UpdatedAt = e.ErasedAt
	}
	state.Version++
	return state
}

func validEmail(email string) bool {
	e := strings.TrimSpace(email)
	if e == "" {
		return false
	}
	at := strings.IndexByte(e, '@')
	return at > 0 && at < len(e)-1
}

func Register(state Patron, fullName, email, phone, address string, now time.Time) ([]Event, error) {
	if state.Version > 0 {
		return nil, ErrDuplicateEmail
	}
	name := strings.TrimSpace(fullName)
	trimmedEmail := strings.TrimSpace(email)
	if name == "" || !validEmail(trimmedEmail) {
		return nil, ErrInvalidPatron
	}
	return []Event{eventsv1.PatronRegistered{
		PatronID:     state.ID,
		FullName:     name,
		Email:        trimmedEmail,
		Phone:        strings.TrimSpace(phone),
		Address:      strings.TrimSpace(address),
		RegisteredAt: now.UTC(),
	}}, nil
}

func UpdateContact(state Patron, email, phone, address string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Status == StatusErased {
		return nil, ErrPatronErased
	}
	trimmedEmail := strings.TrimSpace(email)
	if !validEmail(trimmedEmail) {
		return nil, ErrInvalidPatron
	}
	return []Event{eventsv1.PatronContactUpdated{
		PatronID:  state.ID,
		Email:     trimmedEmail,
		Phone:     strings.TrimSpace(phone),
		Address:   strings.TrimSpace(address),
		UpdatedAt: now.UTC(),
	}}, nil
}

func Suspend(state Patron, reason string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Status == StatusErased {
		return nil, ErrPatronErased
	}
	if state.Status == StatusSuspended {
		return nil, ErrAlreadySuspended
	}
	r := strings.TrimSpace(reason)
	if r == "" {
		return nil, ErrInvalidReason
	}
	return []Event{eventsv1.PatronSuspended{
		PatronID:    state.ID,
		Reason:      r,
		SuspendedAt: now.UTC(),
	}}, nil
}

func Reactivate(state Patron, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Status == StatusErased {
		return nil, ErrPatronErased
	}
	if state.Status != StatusSuspended {
		return nil, ErrNotSuspended
	}
	return []Event{eventsv1.PatronReactivated{
		PatronID:      state.ID,
		ReactivatedAt: now.UTC(),
	}}, nil
}

func Erase(state Patron, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Status == StatusErased {
		return nil, ErrAlreadyErased
	}
	return []Event{eventsv1.PatronErased{
		PatronID: state.ID,
		ErasedAt: now.UTC(),
	}}, nil
}
