package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// IssueKioskCredentialCmd represents the intent to issue a kiosk credential hash for a patient.
type IssueKioskCredentialCmd struct {
	PatientID    uuid.UUID
	CredentialID uuid.UUID
	TokenHash    string
	IssuedAt     time.Time
	ExpiresAt    time.Time
}

// DecideIssueKioskCredential validates and emits KioskCredentialIssued.
func DecideIssueKioskCredential(s PatientState, cmd IssueKioskCredentialCmd) ([]any, error) {
	if !s.Registered {
		return nil, ErrPatientNotFound
	}
	if s.Erased {
		return nil, ErrPatientDataErased
	}
	if cmd.CredentialID == uuid.Nil() || strings.TrimSpace(cmd.TokenHash) == "" || !cmd.ExpiresAt.After(cmd.IssuedAt) {
		return nil, ErrInvalidPatientDetails
	}
	if _, exists := s.Credentials[cmd.CredentialID]; exists {
		return nil, nil
	}
	return []any{
		eventsv1.KioskCredentialIssued{
			PatientID:    s.ID,
			CredentialID: cmd.CredentialID,
			TokenHash:    cmd.TokenHash,
			IssuedAt:     cmd.IssuedAt.UTC(),
			ExpiresAt:    cmd.ExpiresAt.UTC(),
		},
	}, nil
}
