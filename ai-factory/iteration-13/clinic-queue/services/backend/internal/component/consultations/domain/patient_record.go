package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// PatientRecord holds the state of the PatientRecord aggregate.
type PatientRecord struct {
	ID          string    `json:"id"`
	Exists      bool      `json:"exists"`
	Erased      bool      `json:"erased"`
	FullName    string    `json:"full_name,omitempty"`
	DateOfBirth string    `json:"date_of_birth,omitempty"`
	RecordedAt  time.Time `json:"recorded_at"`
	ErasedAt    time.Time `json:"erased_at"`
}

// RecordPatientProfile records a patient's profile from reception (policy-only).
type RecordPatientProfile struct {
	PatientID   string
	FullName    string
	DateOfBirth string
	RecordedAt  time.Time
}

// ErasePatientData erases a patient's personal and clinical data (policy-only).
type ErasePatientData struct {
	PatientID string
	ErasedAt  time.Time
}

// InitialPatientRecord returns the empty starting state for a PatientRecord stream.
func InitialPatientRecord(id string) PatientRecord {
	return PatientRecord{ID: id}
}

// EvolvePatientRecord applies a domain event to PatientRecord state.
func EvolvePatientRecord(s PatientRecord, ev any) PatientRecord {
	switch e := ev.(type) {
	case eventsv1.PatientProfileRecorded:
		s.ID = e.PatientID
		s.Exists = true
		s.Erased = false
		s.FullName = e.FullName
		s.DateOfBirth = e.DateOfBirth
		s.RecordedAt = e.RecordedAt
	case eventsv1.PatientDataErased:
		s.ID = e.PatientID
		s.Erased = true
		s.FullName = ""
		s.DateOfBirth = ""
		s.ErasedAt = e.ErasedAt
	}
	return s
}

func isValidISODate(dob string) bool {
	if dob == "" {
		return false
	}
	_, err := time.Parse("2006-01-02", dob)
	return err == nil
}

// DecideRecordPatientProfile validates and emits PatientProfileRecorded.
// Duplicate deliveries for an existing or erased patient are idempotent no-ops.
func DecideRecordPatientProfile(s PatientRecord, cmd RecordPatientProfile) ([]any, error) {
	if s.Exists || s.Erased {
		return nil, nil
	}
	fullName := strings.TrimSpace(cmd.FullName)
	dob := strings.TrimSpace(cmd.DateOfBirth)
	if strings.TrimSpace(cmd.PatientID) == "" || fullName == "" || !isValidISODate(dob) || cmd.RecordedAt.IsZero() {
		return nil, ErrInvalidPatientProfile
	}
	return []any{eventsv1.PatientProfileRecorded{
		PatientID:   cmd.PatientID,
		FullName:    fullName,
		DateOfBirth: dob,
		RecordedAt:  cmd.RecordedAt.UTC(),
	}}, nil
}

// DecideErasePatientData emits PatientDataErased (idempotent if already erased).
func DecideErasePatientData(s PatientRecord, cmd ErasePatientData) ([]any, error) {
	if s.Erased {
		return nil, nil
	}
	return []any{eventsv1.PatientDataErased{
		PatientID: cmd.PatientID,
		ErasedAt:  cmd.ErasedAt.UTC(),
	}}, nil
}
