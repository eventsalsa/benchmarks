package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// PatientStatus represents a patient's lifecycle state.
type PatientStatus string

const (
	// PatientStatusActive indicates a live patient record.
	PatientStatusActive PatientStatus = "active"
	// PatientStatusErased indicates personal data has been permanently erased.
	PatientStatusErased PatientStatus = "erased"
)

// Patient is the aggregate state for a clinic patient.
type Patient struct {
	PatientID    string
	Status       PatientStatus
	FullName     string
	DateOfBirth  string
	ContactPhone string
	ContactEmail *string
	RegisteredAt time.Time
	ErasedAt     *time.Time
}

// RegisterPatient creates a new Patient aggregate.
type RegisterPatient struct {
	PatientID    string
	FullName     string
	DateOfBirth  string
	ContactPhone string
	ContactEmail *string
	RegisteredAt time.Time
}

// ErasePatientData permanently erases a patient's personal data.
type ErasePatientData struct {
	PatientID string
	ErasedAt  time.Time
}

// InitialPatient returns an empty initial Patient state.
func InitialPatient(id string) Patient {
	return Patient{PatientID: id}
}

// EvolvePatient applies a reception patient event to state.
func EvolvePatient(s Patient, ev any) Patient {
	switch e := ev.(type) {
	case eventsv1.PatientRegistered:
		s.PatientID = e.PatientID
		s.Status = PatientStatusActive
		s.FullName = e.FullName
		s.DateOfBirth = e.DateOfBirth
		s.ContactPhone = e.ContactPhone
		if e.ContactEmail != nil {
			email := *e.ContactEmail
			s.ContactEmail = &email
		} else {
			s.ContactEmail = nil
		}
		s.RegisteredAt = e.RegisteredAt.UTC()
		s.ErasedAt = nil
	case eventsv1.PatientPersonalDataErased:
		erased := e.ErasedAt.UTC()
		s.Status = PatientStatusErased
		s.FullName = ""
		s.DateOfBirth = ""
		s.ContactPhone = ""
		s.ContactEmail = nil
		s.ErasedAt = &erased
	}
	return s
}

// DecideRegisterPatient validates and emits PatientRegistered.
func DecideRegisterPatient(s Patient, cmd RegisterPatient) ([]any, error) {
	if s.Status != "" {
		return nil, ErrDuplicatePatientIdentity
	}
	fullName := strings.TrimSpace(cmd.FullName)
	dob := strings.TrimSpace(cmd.DateOfBirth)
	phone := NormalizePhone(cmd.ContactPhone)
	if fullName == "" || phone == "" || strings.TrimSpace(cmd.PatientID) == "" || cmd.RegisteredAt.IsZero() {
		return nil, ErrInvalidPatientDetails
	}
	parsedDOB, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return nil, ErrInvalidPatientDetails
	}
	regUTC := cmd.RegisteredAt.UTC()
	regDate := time.Date(regUTC.Year(), regUTC.Month(), regUTC.Day(), 0, 0, 0, 0, time.UTC)
	if parsedDOB.After(regDate) {
		return nil, ErrInvalidPatientDetails
	}

	var normEmail *string
	if cmd.ContactEmail != nil {
		trimmed := strings.TrimSpace(*cmd.ContactEmail)
		if trimmed != "" {
			if !isValidEmail(trimmed) {
				return nil, ErrInvalidPatientDetails
			}
			canonical := NormalizeEmail(trimmed)
			normEmail = &canonical
		}
	}

	return []any{eventsv1.PatientRegistered{
		PatientID:    cmd.PatientID,
		FullName:     fullName,
		DateOfBirth:  dob,
		ContactPhone: strings.TrimSpace(cmd.ContactPhone),
		ContactEmail: normEmail,
		RegisteredAt: regUTC,
	}}, nil
}

// DecideErasePatientData erases personal data or returns a zero-event idempotent no-op.
func DecideErasePatientData(s Patient, cmd ErasePatientData) ([]any, error) {
	if s.Status == "" {
		return nil, ErrPatientNotFound
	}
	if s.Status == PatientStatusErased {
		return nil, nil
	}
	if cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidPatientDetails
	}
	return []any{eventsv1.PatientPersonalDataErased{
		PatientID: s.PatientID,
		ErasedAt:  cmd.ErasedAt.UTC(),
	}}, nil
}

// NormalizePhone strips formatting punctuation while preserving a leading '+' and digits.
func NormalizePhone(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	hasDigits := false
	for i, r := range trimmed {
		if r == '+' && i == 0 {
			b.WriteRune(r)
			continue
		}
		if unicode.IsDigit(r) {
			b.WriteRune(r)
			hasDigits = true
		}
	}
	if !hasDigits {
		return ""
	}
	return b.String()
}

// NormalizeEmail canonicalizes an email address for blind-index hashing.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func isValidEmail(raw string) bool {
	if strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw {
		return false
	}
	at := strings.IndexByte(raw, '@')
	if at <= 0 || at == len(raw)-1 {
		return false
	}
	domain := raw[at+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}
