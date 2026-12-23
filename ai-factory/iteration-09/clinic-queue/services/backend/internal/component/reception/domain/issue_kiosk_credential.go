package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type IssueKioskCredential struct {
	CredentialID string
	KioskID      string
	LocationID   string
	SecretHash   string
	KeyVersion   int64
	IssuedAt     time.Time
}

func DecideIssueKioskCredential(state KioskCredentialState, cmd IssueKioskCredential) ([]any, error) {
	credentialID := strings.TrimSpace(cmd.CredentialID)
	kioskID := strings.TrimSpace(cmd.KioskID)
	locationID := strings.TrimSpace(cmd.LocationID)
	secretHash := strings.TrimSpace(cmd.SecretHash)
	if credentialID == "" || kioskID == "" || locationID == "" || secretHash == "" || cmd.KeyVersion != 1 {
		return nil, ErrInvalidKioskCredential
	}
	if state.Exists {
		return nil, ErrKioskCredentialAlreadyExists
	}
	return []any{eventsv1.KioskCredentialIssued{
		CredentialID: credentialID,
		KioskID:      kioskID,
		LocationID:   locationID,
		SecretHash:   secretHash,
		KeyVersion:   1,
		IssuedAt:     cmd.IssuedAt,
	}}, nil
}
