package domain

import (
	"net/mail"
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

// RegisterPatron command intent.
type RegisterPatron struct {
	PatronID         string
	MembershipNumber string
	FullName         string
	Email            string
	Phone            string
	Address          string
	RegisteredAt     time.Time
}

// UpdatePatronContact command intent.
type UpdatePatronContact struct {
	PatronID  string
	Email     string
	Phone     string
	Address   string
	UpdatedAt time.Time
}

// SuspendPatron command intent.
type SuspendPatron struct {
	PatronID    string
	Reason      string
	SuspendedAt time.Time
}

// ReinstatePatron command intent.
type ReinstatePatron struct {
	PatronID     string
	ReinstatedAt time.Time
}

// ErasePatron command intent.
type ErasePatron struct {
	PatronID string
	ErasedAt time.Time
}

// NormalizeEmail canonicalizes email for storage and blind-index hashing.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func isValidEmail(raw string) bool {
	addr, err := mail.ParseAddress(raw)
	if err != nil {
		return false
	}
	return addr.Address == raw && strings.Contains(raw, "@")
}

// DecideRegisterPatron validates and emits PatronRegistered.
func DecideRegisterPatron(s Patron, cmd RegisterPatron) ([]any, error) {
	if s.Exists {
		return nil, ErrDuplicatePatron
	}
	membership := strings.TrimSpace(cmd.MembershipNumber)
	fullName := strings.TrimSpace(cmd.FullName)
	email := NormalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	address := strings.TrimSpace(cmd.Address)
	if strings.TrimSpace(cmd.PatronID) == "" ||
		membership == "" ||
		fullName == "" ||
		email == "" || !isValidEmail(email) ||
		phone == "" ||
		address == "" ||
		cmd.RegisteredAt.IsZero() {
		return nil, ErrInvalidPatronInput
	}
	return []any{events.PatronRegistered{
		PatronID:         cmd.PatronID,
		MembershipNumber: membership,
		FullName:         fullName,
		Email:            email,
		Phone:            phone,
		Address:          address,
		RegisteredAt:     cmd.RegisteredAt.UTC(),
	}}, nil
}

// DecideUpdatePatronContact validates and emits PatronContactUpdated.
func DecideUpdatePatronContact(s Patron, cmd UpdatePatronContact) ([]any, error) {
	if !s.Exists {
		return nil, ErrPatronNotFound
	}
	if s.Status == StatusErased {
		return nil, ErrPatronErased
	}
	email := NormalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	address := strings.TrimSpace(cmd.Address)
	if email == "" || !isValidEmail(email) || phone == "" || address == "" || cmd.UpdatedAt.IsZero() {
		return nil, ErrInvalidContactInput
	}
	return []any{events.PatronContactUpdated{
		PatronID:  s.PatronID,
		Email:     email,
		Phone:     phone,
		Address:   address,
		UpdatedAt: cmd.UpdatedAt.UTC(),
	}}, nil
}

// DecideSuspendPatron validates and emits PatronSuspended.
func DecideSuspendPatron(s Patron, cmd SuspendPatron) ([]any, error) {
	if !s.Exists {
		return nil, ErrPatronNotFound
	}
	if s.Status == StatusErased {
		return nil, ErrPatronErased
	}
	if s.Status == StatusSuspended {
		return nil, ErrAlreadySuspended
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.SuspendedAt.IsZero() {
		return nil, ErrInvalidPatronInput
	}
	return []any{events.PatronSuspended{
		PatronID:    s.PatronID,
		Reason:      reason,
		SuspendedAt: cmd.SuspendedAt.UTC(),
	}}, nil
}

// DecideReinstatePatron validates and emits PatronReinstated.
func DecideReinstatePatron(s Patron, cmd ReinstatePatron) ([]any, error) {
	if !s.Exists {
		return nil, ErrPatronNotFound
	}
	if s.Status == StatusErased {
		return nil, ErrPatronErased
	}
	if s.Status != StatusSuspended {
		return nil, ErrNotSuspended
	}
	if cmd.ReinstatedAt.IsZero() {
		return nil, ErrInvalidPatronInput
	}
	return []any{events.PatronReinstated{
		PatronID:     s.PatronID,
		ReinstatedAt: cmd.ReinstatedAt.UTC(),
	}}, nil
}

// DecideErasePatron validates and emits PatronErased.
func DecideErasePatron(s Patron, cmd ErasePatron) ([]any, error) {
	if !s.Exists {
		return nil, ErrPatronNotFound
	}
	if s.Status == StatusErased {
		return nil, ErrAlreadyErased
	}
	if cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidPatronInput
	}
	return []any{events.PatronErased{
		PatronID: s.PatronID,
		ErasedAt: cmd.ErasedAt.UTC(),
	}}, nil
}
