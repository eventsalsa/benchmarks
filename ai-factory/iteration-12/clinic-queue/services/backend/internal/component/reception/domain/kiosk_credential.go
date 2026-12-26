package domain

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// KioskCredentialStreamType is the event-store stream type for KioskCredential aggregates.
const KioskCredentialStreamType = "KioskCredential" // #nosec G101 -- aggregate stream type name, not a secret

// Credential status values.
const (
	CredentialStatusActive  = "active"
	CredentialStatusRevoked = "revoked"
)

// KioskCredential is the event-sourced state for a patient's kiosk credential.
type KioskCredential struct {
	ID         uuid.UUID
	Exists     bool
	PatientID  uuid.UUID
	TokenHash  string
	Status     string
	ExpiresAt  time.Time
	IssuedAt   time.Time
	VerifiedAt time.Time
	RevokedAt  time.Time
}

// InitialKioskCredential returns the initial state for a KioskCredential stream.
func InitialKioskCredential(id string) KioskCredential {
	parsed, _ := uuid.Parse(id)
	return KioskCredential{ID: parsed}
}

// EvolveKioskCredential applies a reception domain event to KioskCredential state.
func EvolveKioskCredential(state KioskCredential, event any) KioskCredential {
	switch ev := event.(type) {
	case eventsv1.KioskCredentialIssued:
		state.ID = ev.CredentialID
		state.Exists = true
		state.PatientID = ev.PatientID
		state.TokenHash = ev.TokenHash
		state.Status = CredentialStatusActive
		state.ExpiresAt = ev.ExpiresAt
		state.IssuedAt = ev.IssuedAt
	case eventsv1.KioskCredentialVerified:
		state.VerifiedAt = ev.VerifiedAt
	case eventsv1.KioskCredentialRevoked:
		state.Status = CredentialStatusRevoked
		state.RevokedAt = ev.RevokedAt
	}
	return state
}

// HashKioskToken computes the hex-encoded SHA-256 digest of a plaintext kiosk token.
func HashKioskToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// IssueKioskCredential command payload.
type IssueKioskCredential struct {
	CredentialID  uuid.UUID
	PatientID     uuid.UUID
	TokenHash     string
	ExpiresAt     time.Time
	IssuedAt      time.Time
	PatientExists bool
	PatientErased bool
}

// DecideIssueKioskCredential validates invariants and emits KioskCredentialIssued.
func DecideIssueKioskCredential(state KioskCredential, cmd IssueKioskCredential) ([]any, error) {
	if cmd.CredentialID == uuid.Nil() || cmd.PatientID == uuid.Nil() || cmd.TokenHash == "" {
		return nil, ErrInvalidPatientDetails
	}
	if !cmd.PatientExists {
		return nil, ErrPatientNotFound
	}
	if cmd.PatientErased {
		return nil, ErrPatientErased
	}
	if !cmd.ExpiresAt.After(cmd.IssuedAt) {
		return nil, ErrInvalidExpiry
	}
	if state.Exists {
		return nil, ErrInvalidPatientDetails
	}
	return []any{
		eventsv1.KioskCredentialIssued{
			CredentialID: cmd.CredentialID,
			PatientID:    cmd.PatientID,
			TokenHash:    cmd.TokenHash,
			ExpiresAt:    cmd.ExpiresAt.UTC(),
			IssuedAt:     cmd.IssuedAt.UTC(),
		},
	}, nil
}

// VerifyKioskCredential command payload.
type VerifyKioskCredential struct {
	CredentialID       uuid.UUID
	PresentedTokenHash string
	VerifiedAt         time.Time
}

// DecideVerifyKioskCredential validates existence, revocation, expiry, and constant-time hash equality.
func DecideVerifyKioskCredential(state KioskCredential, cmd VerifyKioskCredential) ([]any, error) {
	if !state.Exists {
		return nil, ErrCredentialNotFound
	}
	if state.Status == CredentialStatusRevoked {
		return nil, ErrCredentialRevoked
	}
	if !cmd.VerifiedAt.Before(state.ExpiresAt) {
		return nil, ErrCredentialExpired
	}
	if subtle.ConstantTimeCompare([]byte(state.TokenHash), []byte(cmd.PresentedTokenHash)) != 1 {
		return nil, ErrCredentialInvalid
	}
	return []any{
		eventsv1.KioskCredentialVerified{
			CredentialID: state.ID,
			PatientID:    state.PatientID,
			VerifiedAt:   cmd.VerifiedAt.UTC(),
		},
	}, nil
}

// RevokeKioskCredential command payload.
type RevokeKioskCredential struct {
	CredentialID uuid.UUID
	RevokedAt    time.Time
}

// DecideRevokeKioskCredential revokes an active credential. Already-revoked is an idempotent no-op.
func DecideRevokeKioskCredential(state KioskCredential, cmd RevokeKioskCredential) ([]any, error) {
	if !state.Exists {
		return nil, ErrCredentialNotFound
	}
	if state.Status == CredentialStatusRevoked {
		return nil, nil
	}
	return []any{
		eventsv1.KioskCredentialRevoked{
			CredentialID: state.ID,
			PatientID:    state.PatientID,
			RevokedAt:    cmd.RevokedAt.UTC(),
		},
	}, nil
}
