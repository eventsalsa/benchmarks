package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// KioskCredential tracks an issued kiosk credential inside PatientState.
type KioskCredential struct {
	CredentialID uuid.UUID
	TokenHash    string
	IssuedAt     time.Time
	ExpiresAt    time.Time
	VerifiedAt   time.Time
	Revoked      bool
	RevokedAt    time.Time
}

// PatientState holds the event-sourced state of a clinic patient.
type PatientState struct {
	ID           uuid.UUID
	Registered   bool
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	RegisteredAt time.Time
	Erased       bool
	EraseReason  string
	ErasedAt     time.Time
	Credentials  map[uuid.UUID]KioskCredential
}

// InitialPatient constructs the empty initial state for a patient stream.
func InitialPatient(id string) PatientState {
	parsed, _ := uuid.Parse(id)
	return PatientState{
		ID:          parsed,
		Credentials: make(map[uuid.UUID]KioskCredential),
	}
}

// EvolvePatient applies a patient domain event to PatientState.
func EvolvePatient(s PatientState, ev any) PatientState {
	if s.Credentials == nil {
		s.Credentials = make(map[uuid.UUID]KioskCredential)
	}
	switch e := ev.(type) {
	case eventsv1.PatientRegistered:
		s.ID = e.PatientID
		s.Registered = true
		s.FullName = e.FullName
		s.Email = e.Email
		s.Phone = e.Phone
		s.DateOfBirth = e.DateOfBirth
		s.RegisteredAt = e.RegisteredAt
	case eventsv1.PatientErased:
		s.Erased = true
		s.EraseReason = e.Reason
		s.ErasedAt = e.ErasedAt
		s.FullName = ""
		s.Email = ""
		s.Phone = ""
		s.DateOfBirth = ""
	case eventsv1.KioskCredentialIssued:
		s.Credentials[e.CredentialID] = KioskCredential{
			CredentialID: e.CredentialID,
			TokenHash:    e.TokenHash,
			IssuedAt:     e.IssuedAt,
			ExpiresAt:    e.ExpiresAt,
		}
	case eventsv1.KioskCredentialVerified:
		if cred, ok := s.Credentials[e.CredentialID]; ok {
			cred.VerifiedAt = e.VerifiedAt
			s.Credentials[e.CredentialID] = cred
		}
	case eventsv1.KioskCredentialRevoked:
		if cred, ok := s.Credentials[e.CredentialID]; ok {
			cred.Revoked = true
			cred.RevokedAt = e.RevokedAt
			s.Credentials[e.CredentialID] = cred
		}
	}
	return s
}
