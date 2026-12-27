package domain

import (
	"net/mail"
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// Patient holds the state of the Patient aggregate.
type Patient struct {
	ID           string    `json:"id"`
	Exists       bool      `json:"exists"`
	Erased       bool      `json:"erased"`
	FullName     string    `json:"full_name,omitempty"`
	Email        string    `json:"email,omitempty"`
	Phone        string    `json:"phone,omitempty"`
	DateOfBirth  string    `json:"date_of_birth,omitempty"`
	RegisteredAt time.Time `json:"registered_at"`
	ErasedAt     time.Time `json:"erased_at"`
	EraseReason  string    `json:"erase_reason,omitempty"`
}

// RegisterPatient commands initial patient registration.
type RegisterPatient struct {
	PatientID    string
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	RegisteredAt time.Time
	EmailExists  bool
}

// ErasePatient commands GDPR erasure of a patient's personal data.
type ErasePatient struct {
	PatientID string
	Reason    string
	ErasedAt  time.Time
}

// InitialPatient returns the empty starting state for a Patient stream.
func InitialPatient(id string) Patient {
	return Patient{ID: id}
}

// EvolvePatient applies a domain event to Patient state.
func EvolvePatient(s Patient, ev any) Patient {
	switch e := ev.(type) {
	case eventsv1.PatientRegistered:
		s.ID = e.PatientID
		s.Exists = true
		s.Erased = false
		s.FullName = e.FullName
		s.Email = e.Email
		s.Phone = e.Phone
		s.DateOfBirth = e.DateOfBirth
		s.RegisteredAt = e.RegisteredAt
	case eventsv1.PatientErased:
		s.Erased = true
		s.FullName = ""
		s.Email = ""
		s.Phone = ""
		s.DateOfBirth = ""
		s.ErasedAt = e.ErasedAt
		s.EraseReason = e.Reason
	}
	return s
}

// CanonicalizeEmail normalizes email addresses for blind indexing and comparison.
func CanonicalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isValidEmail(email string) bool {
	if email == "" || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func isValidDateOfBirth(dob string, ref time.Time) bool {
	parsed, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return false
	}
	today := time.Date(ref.UTC().Year(), ref.UTC().Month(), ref.UTC().Day(), 0, 0, 0, 0, time.UTC)
	return !parsed.After(today)
}

// DecideRegisterPatient validates and emits PatientRegistered.
func DecideRegisterPatient(s Patient, cmd RegisterPatient) ([]any, error) {
	if s.Exists {
		return nil, ErrDuplicatePatientEmail
	}
	fullName := strings.TrimSpace(cmd.FullName)
	email := CanonicalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	dob := strings.TrimSpace(cmd.DateOfBirth)
	regAt := cmd.RegisteredAt.UTC()
	if regAt.IsZero() {
		return nil, ErrInvalidPatientDetails
	}
	if fullName == "" || !isValidEmail(email) || phone == "" || !isValidDateOfBirth(dob, regAt) {
		return nil, ErrInvalidPatientDetails
	}
	if cmd.EmailExists {
		return nil, ErrDuplicatePatientEmail
	}
	return []any{eventsv1.PatientRegistered{
		PatientID:    cmd.PatientID,
		FullName:     fullName,
		Email:        email,
		Phone:        phone,
		DateOfBirth:  dob,
		RegisteredAt: regAt,
	}}, nil
}

// DecideErasePatient validates and emits PatientErased (idempotent if already erased).
func DecideErasePatient(s Patient, cmd ErasePatient) ([]any, error) {
	if !s.Exists {
		return nil, ErrPatientNotFound
	}
	if s.Erased {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "gdpr_erasure"
	}
	return []any{eventsv1.PatientErased{
		PatientID: s.ID,
		ErasedAt:  cmd.ErasedAt.UTC(),
		Reason:    reason,
	}}, nil
}
