package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode"

	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type PatronStatus string

const (
	PatronStatusUnknown   PatronStatus = ""
	PatronStatusActive    PatronStatus = "active"
	PatronStatusSuspended PatronStatus = "suspended"
	PatronStatusErased    PatronStatus = "erased"
)

type PatronState struct {
	ID                 string
	FullName           string
	Email              string
	Phone              string
	Status             PatronStatus
	SuspensionReason   string
	SuspendedAt        *time.Time
	SuspensionLiftedAt *time.Time
	RegisteredAt       time.Time
	UpdatedAt          time.Time
	ErasedAt           *time.Time
	Version            int64
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isValidEmail(email string) bool {
	if email == "" || strings.IndexFunc(email, unicode.IsSpace) >= 0 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	local, domainPart, ok := strings.Cut(email, "@")
	if !ok || local == "" || domainPart == "" || strings.Contains(domainPart, "@") {
		return false
	}
	if !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return false
	}
	return true
}

func InitialPatron(id string) PatronState {
	return PatronState{ID: id}
}

func EvolvePatron(state PatronState, event any) PatronState {
	switch ev := event.(type) {
	case eventsv1.PatronRegistered:
		state.ID = ev.PatronID
		state.FullName = ev.FullName
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.Status = PatronStatusActive
		state.RegisteredAt = ev.RegisteredAt
		state.UpdatedAt = ev.RegisteredAt
		state.ErasedAt = nil
		state.Version++
	case eventsv1.PatronContactUpdated:
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.UpdatedAt = ev.UpdatedAt
		state.Version++
	case eventsv1.PatronSuspended:
		suspendedAt := ev.SuspendedAt
		state.Status = PatronStatusSuspended
		state.SuspensionReason = ev.Reason
		state.SuspendedAt = &suspendedAt
		state.UpdatedAt = ev.SuspendedAt
		state.Version++
	case eventsv1.PatronSuspensionLifted:
		liftedAt := ev.LiftedAt
		state.Status = PatronStatusActive
		state.SuspensionReason = ""
		state.SuspendedAt = nil
		state.SuspensionLiftedAt = &liftedAt
		state.UpdatedAt = ev.LiftedAt
		state.Version++
	case eventsv1.PatronErased:
		erasedAt := ev.ErasedAt
		state.Email = ""
		state.Phone = ""
		state.Status = PatronStatusErased
		state.SuspensionReason = ""
		state.SuspendedAt = nil
		state.UpdatedAt = ev.ErasedAt
		state.ErasedAt = &erasedAt
		state.Version++
	}
	return state
}

type RegisterPatron struct {
	PatronID     string
	FullName     string
	Email        string
	Phone        string
	RegisteredAt time.Time
}

func DecideRegisterPatron(state PatronState, cmd RegisterPatron) ([]any, error) {
	id := strings.TrimSpace(cmd.PatronID)
	name := strings.TrimSpace(cmd.FullName)
	email := NormalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	if id == "" || name == "" || phone == "" || !isValidEmail(email) || containsNul(id, name, email, phone) {
		return nil, ErrInvalidPatronInput
	}
	if state.Status == PatronStatusErased {
		return nil, ErrPatronKeyDestroyed
	}
	if state.Status == PatronStatusActive || state.Status == PatronStatusSuspended {
		if state.FullName == name && state.Email == email && state.Phone == phone {
			return nil, nil
		}
		return nil, ErrInvalidPatronInput
	}
	return []any{eventsv1.PatronRegistered{
		PatronID:     id,
		FullName:     name,
		Email:        email,
		Phone:        phone,
		RegisteredAt: cmd.RegisteredAt.UTC(),
	}}, nil
}

type UpdatePatronContact struct {
	PatronID  string
	Email     string
	Phone     string
	UpdatedAt time.Time
}

func DecideUpdatePatronContact(state PatronState, cmd UpdatePatronContact) ([]any, error) {
	if state.Status == PatronStatusUnknown {
		return nil, ErrPatronNotFound
	}
	if state.Status == PatronStatusErased {
		return nil, ErrPatronErased
	}
	email := NormalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	if phone == "" || !isValidEmail(email) || containsNul(email, phone) {
		return nil, ErrInvalidPatronInput
	}
	if state.Email == email && state.Phone == phone {
		return nil, nil
	}
	return []any{eventsv1.PatronContactUpdated{
		PatronID:  state.ID,
		Email:     email,
		Phone:     phone,
		UpdatedAt: cmd.UpdatedAt.UTC(),
	}}, nil
}

type ErasePatron struct {
	PatronID string
	ErasedAt time.Time
}

func DecideErasePatron(state PatronState, cmd ErasePatron) ([]any, error) {
	if state.Status == PatronStatusUnknown {
		return nil, ErrPatronNotFound
	}
	if state.Status == PatronStatusErased {
		return nil, nil
	}
	return []any{eventsv1.PatronErased{
		PatronID: state.ID,
		ErasedAt: cmd.ErasedAt.UTC(),
	}}, nil
}

type SuspendPatron struct {
	PatronID     string
	Reason       string
	LateFeeCount int64
	SuspendedAt  time.Time
}

func DecideSuspendPatron(state PatronState, cmd SuspendPatron) ([]any, error) {
	if state.Status == PatronStatusUnknown {
		return nil, ErrPatronNotFound
	}
	if state.Status == PatronStatusErased {
		return nil, ErrPatronErased
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.LateFeeCount <= 0 || containsNul(reason) {
		return nil, ErrInvalidPatronInput
	}
	if state.Status == PatronStatusSuspended {
		return nil, nil
	}
	return []any{eventsv1.PatronSuspended{
		PatronID:     state.ID,
		Reason:       reason,
		LateFeeCount: cmd.LateFeeCount,
		SuspendedAt:  cmd.SuspendedAt.UTC(),
	}}, nil
}

type LiftPatronSuspension struct {
	PatronID string
	LiftedAt time.Time
}

func DecideLiftPatronSuspension(state PatronState, cmd LiftPatronSuspension) ([]any, error) {
	if state.Status == PatronStatusUnknown {
		return nil, ErrPatronNotFound
	}
	if state.Status == PatronStatusErased {
		return nil, ErrPatronErased
	}
	if state.Status != PatronStatusSuspended {
		return nil, ErrPatronNotSuspended
	}
	return []any{eventsv1.PatronSuspensionLifted{
		PatronID: state.ID,
		LiftedAt: cmd.LiftedAt.UTC(),
	}}, nil
}
