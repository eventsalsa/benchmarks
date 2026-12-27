package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

// RegisterPatron registers a new active patron.
type RegisterPatron struct {
	PatronID     string
	FullName     string
	Email        string
	Phone        *string
	Address      *string
	RegisteredAt time.Time
}

// UpdatePatronContact updates contact details for an active patron.
type UpdatePatronContact struct {
	PatronID  string
	FullName  string
	Email     string
	Phone     *string
	Address   *string
	UpdatedAt time.Time
}

const (
	// ThresholdUnpaidFineCents is $10.00 USD in cumulative unpaid fines.
	ThresholdUnpaidFineCents int64 = 1000
	// UnpaidFinesSuspensionReason is emitted when unpaid fines reach the auto-suspension threshold.
	UnpaidFinesSuspensionReason = "unpaid fines reached $10.00 USD threshold"
)

// SuspendPatron suspends an active patron.
type SuspendPatron struct {
	PatronID    string
	Reason      string
	SuspendedAt time.Time
}

// SuspendPatronForUnpaidFines is the policy-only command suspending a patron whose unpaid fines reached $10.00 USD.
type SuspendPatronForUnpaidFines struct {
	PatronID    string
	SuspendedAt time.Time
}

// FineAssessedNotice is the translated local notice for fines.integration.fine_assessed.v1.
type FineAssessedNotice struct {
	PatronID         string
	TotalUnpaidCents int64
	AssessedAt       time.Time
}

// UnpaidFinesSuspensionPolicy returns a SuspendPatronForUnpaidFines intent when total_unpaid_cents >= 1000.
func UnpaidFinesSuspensionPolicy(n FineAssessedNotice) *SuspendPatronForUnpaidFines {
	if n.TotalUnpaidCents < ThresholdUnpaidFineCents {
		return nil
	}
	return &SuspendPatronForUnpaidFines{
		PatronID:    n.PatronID,
		SuspendedAt: n.AssessedAt.UTC(),
	}
}

// ReinstatePatron reinstates a suspended patron back to active.
type ReinstatePatron struct {
	PatronID     string
	ReinstatedAt time.Time
}

// OverrideSuspension overrides a patron's suspension back to active with a required reason and manager actor.
type OverrideSuspension struct {
	PatronID     string
	Reason       string
	OverriddenBy string
	OverriddenAt time.Time
}

// ErasePatronData permanently erases a patron's personal data.
type ErasePatronData struct {
	PatronID string
	ErasedAt time.Time
}

// NormalizeEmail returns a trimmed lowercase email string.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func normalizeOptionalField(raw *string, invalidErr error) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, invalidErr
	}
	return &trimmed, nil
}

// DecideRegisterPatron validates and emits PatronRegistered.
func DecideRegisterPatron(s Patron, cmd RegisterPatron) ([]any, error) {
	if s.Status != StatusUnknown {
		return nil, ErrPatronAlreadyExists
	}
	id := strings.TrimSpace(cmd.PatronID)
	name := strings.TrimSpace(cmd.FullName)
	email := NormalizeEmail(cmd.Email)
	if id == "" || name == "" || email == "" || cmd.RegisteredAt.IsZero() {
		return nil, ErrInvalidPatronDetails
	}
	phone, err := normalizeOptionalField(cmd.Phone, ErrInvalidPatronDetails)
	if err != nil {
		return nil, err
	}
	address, err := normalizeOptionalField(cmd.Address, ErrInvalidPatronDetails)
	if err != nil {
		return nil, err
	}
	return []any{eventsv1.PatronRegistered{
		PatronID:     id,
		FullName:     name,
		Email:        email,
		Phone:        phone,
		Address:      address,
		RegisteredAt: cmd.RegisteredAt.UTC(),
	}}, nil
}

// DecideUpdatePatronContact validates and emits PatronContactUpdated.
func DecideUpdatePatronContact(s Patron, cmd UpdatePatronContact) ([]any, error) {
	switch s.Status {
	case StatusUnknown:
		return nil, ErrPatronNotFound
	case StatusErased:
		return nil, ErrPatronErased
	case StatusSuspended:
		return nil, ErrPatronSuspended
	case StatusActive:
	}
	name := strings.TrimSpace(cmd.FullName)
	email := NormalizeEmail(cmd.Email)
	if name == "" || email == "" || cmd.UpdatedAt.IsZero() {
		return nil, ErrInvalidContactDetails
	}
	phone, err := normalizeOptionalField(cmd.Phone, ErrInvalidContactDetails)
	if err != nil {
		return nil, err
	}
	address, err := normalizeOptionalField(cmd.Address, ErrInvalidContactDetails)
	if err != nil {
		return nil, err
	}
	return []any{eventsv1.PatronContactUpdated{
		PatronID:  s.ID,
		FullName:  name,
		Email:     email,
		Phone:     phone,
		Address:   address,
		UpdatedAt: cmd.UpdatedAt.UTC(),
	}}, nil
}

// DecideSuspendPatron validates and emits PatronSuspended.
func DecideSuspendPatron(s Patron, cmd SuspendPatron) ([]any, error) {
	switch s.Status {
	case StatusUnknown:
		return nil, ErrPatronNotFound
	case StatusErased:
		return nil, ErrPatronErased
	case StatusSuspended:
		return nil, ErrPatronAlreadySuspended
	case StatusActive:
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.SuspendedAt.IsZero() {
		return nil, ErrInvalidPatronDetails
	}
	return []any{eventsv1.PatronSuspended{
		PatronID:    s.ID,
		Reason:      reason,
		SuspendedAt: cmd.SuspendedAt.UTC(),
	}}, nil
}

// DecideSuspendPatronForUnpaidFines emits PatronSuspended for active patrons and no-ops idempotently if already suspended.
func DecideSuspendPatronForUnpaidFines(s Patron, cmd SuspendPatronForUnpaidFines) ([]any, error) {
	switch s.Status {
	case StatusUnknown:
		return nil, ErrPatronNotFound
	case StatusErased:
		return nil, ErrPatronErased
	case StatusSuspended:
		return nil, nil
	case StatusActive:
	}
	if cmd.SuspendedAt.IsZero() {
		return nil, ErrInvalidPatronDetails
	}
	return []any{eventsv1.PatronSuspended{
		PatronID:    s.ID,
		Reason:      UnpaidFinesSuspensionReason,
		SuspendedAt: cmd.SuspendedAt.UTC(),
	}}, nil
}

// DecideReinstatePatron validates and emits PatronReinstated.
func DecideReinstatePatron(s Patron, cmd ReinstatePatron) ([]any, error) {
	switch s.Status {
	case StatusUnknown:
		return nil, ErrPatronNotFound
	case StatusErased:
		return nil, ErrPatronErased
	case StatusActive:
		return nil, ErrPatronNotSuspended
	case StatusSuspended:
	}
	if cmd.ReinstatedAt.IsZero() {
		return nil, ErrInvalidPatronDetails
	}
	return []any{eventsv1.PatronReinstated{
		PatronID:     s.ID,
		ReinstatedAt: cmd.ReinstatedAt.UTC(),
	}}, nil
}

// DecideOverrideSuspension validates and emits SuspensionOverridden.
func DecideOverrideSuspension(s Patron, cmd OverrideSuspension) ([]any, error) {
	switch s.Status {
	case StatusUnknown:
		return nil, ErrPatronNotFound
	case StatusErased:
		return nil, ErrPatronErased
	case StatusActive:
		return nil, ErrPatronNotSuspended
	case StatusSuspended:
	}
	reason := strings.TrimSpace(cmd.Reason)
	overriddenBy := strings.TrimSpace(cmd.OverriddenBy)
	if reason == "" || overriddenBy == "" {
		return nil, ErrInvalidOverrideReason
	}
	if cmd.OverriddenAt.IsZero() {
		return nil, ErrInvalidPatronDetails
	}
	return []any{eventsv1.SuspensionOverridden{
		PatronID:     s.ID,
		Reason:       reason,
		OverriddenBy: overriddenBy,
		OverriddenAt: cmd.OverriddenAt.UTC(),
	}}, nil
}

// DecideErasePatronData emits PatronDataErased (idempotent if already erased).
func DecideErasePatronData(s Patron, cmd ErasePatronData) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrPatronNotFound
	}
	if cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidPatronDetails
	}
	return []any{eventsv1.PatronDataErased{
		PatronID: s.ID,
		ErasedAt: cmd.ErasedAt.UTC(),
	}}, nil
}
