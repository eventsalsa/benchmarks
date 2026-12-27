package domain

import (
	"crypto/subtle"
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// KioskCredentialStatus represents a kiosk credential lifecycle state.
type KioskCredentialStatus string

const (
	// KioskCredentialStatusActive indicates a valid, non-revoked credential.
	KioskCredentialStatusActive KioskCredentialStatus = "active"
	// KioskCredentialStatusRevoked indicates a revoked credential.
	KioskCredentialStatusRevoked KioskCredentialStatus = "revoked"
)

// KioskCredential is the aggregate state for a self-service kiosk credential.
type KioskCredential struct {
	CredentialID   string
	KioskID        string
	Label          string
	SecretHash     []byte
	Status         KioskCredentialStatus
	ExpiresAt      time.Time
	IssuedAt       time.Time
	LastVerifiedAt *time.Time
}

// IssueKioskCredential creates a new expiring kiosk credential storing only its non-reversible verifier.
type IssueKioskCredential struct {
	CredentialID string
	KioskID      string
	Label        string
	SecretHash   []byte
	ExpiresAt    time.Time
	IssuedAt     time.Time
}

// VerifyKioskCredential verifies a presented secret verifier against the stored hash.
type VerifyKioskCredential struct {
	CredentialID  string
	PresentedHash []byte
	VerifiedAt    time.Time
}

// InitialKioskCredential returns an empty initial KioskCredential state.
func InitialKioskCredential(id string) KioskCredential {
	return KioskCredential{CredentialID: id}
}

// EvolveKioskCredential applies a kiosk credential event to state.
func EvolveKioskCredential(s KioskCredential, ev any) KioskCredential {
	switch e := ev.(type) {
	case eventsv1.KioskCredentialIssued:
		s.CredentialID = e.CredentialID
		s.KioskID = e.KioskID
		s.Label = e.Label
		s.Status = KioskCredentialStatusActive
		s.ExpiresAt = e.ExpiresAt.UTC()
		s.IssuedAt = e.IssuedAt.UTC()
	case eventsv1.KioskCredentialVerified:
		verified := e.VerifiedAt.UTC()
		s.LastVerifiedAt = &verified
	}
	return s
}

// DecideIssueKioskCredential validates parameters and emits KioskCredentialIssued.
func DecideIssueKioskCredential(s KioskCredential, cmd IssueKioskCredential) ([]any, error) {
	if s.Status != "" {
		return nil, ErrInvalidKioskCredentialParameters
	}
	kioskID := strings.TrimSpace(cmd.KioskID)
	label := strings.TrimSpace(cmd.Label)
	if strings.TrimSpace(cmd.CredentialID) == "" || kioskID == "" || label == "" || len(cmd.SecretHash) == 0 {
		return nil, ErrInvalidKioskCredentialParameters
	}
	if cmd.IssuedAt.IsZero() || cmd.ExpiresAt.IsZero() || !cmd.ExpiresAt.UTC().After(cmd.IssuedAt.UTC()) {
		return nil, ErrInvalidKioskCredentialParameters
	}
	return []any{eventsv1.KioskCredentialIssued{
		CredentialID: cmd.CredentialID,
		KioskID:      kioskID,
		Label:        label,
		ExpiresAt:    cmd.ExpiresAt.UTC(),
		IssuedAt:     cmd.IssuedAt.UTC(),
	}}, nil
}

// DecideVerifyKioskCredential checks active status, expiry, and constant-time hash equality.
func DecideVerifyKioskCredential(s KioskCredential, cmd VerifyKioskCredential) ([]any, error) {
	if s.Status != KioskCredentialStatusActive || len(s.SecretHash) == 0 || len(cmd.PresentedHash) == 0 {
		return nil, ErrInvalidOrInactiveKioskCredential
	}
	if cmd.VerifiedAt.IsZero() || !s.ExpiresAt.After(cmd.VerifiedAt.UTC()) {
		return nil, ErrInvalidOrInactiveKioskCredential
	}
	if subtle.ConstantTimeCompare(s.SecretHash, cmd.PresentedHash) != 1 {
		return nil, ErrInvalidOrInactiveKioskCredential
	}
	return []any{eventsv1.KioskCredentialVerified{
		CredentialID: s.CredentialID,
		KioskID:      s.KioskID,
		VerifiedAt:   cmd.VerifiedAt.UTC(),
	}}, nil
}
