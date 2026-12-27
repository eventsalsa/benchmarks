package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// KioskLockoutThreshold is the number of consecutive failed verifications before auto-revocation.
const KioskLockoutThreshold int64 = 5

// KioskCredential revocation reasons.
const (
	RevokeReasonLockout       = "lockout"
	RevokeReasonPatientErased = "patient_erased"
	RevokeReasonManual        = "manual"
)

// KioskCredential holds the state of the KioskCredential aggregate.
type KioskCredential struct {
	ID             string    `json:"id"`
	Exists         bool      `json:"exists"`
	PatientID      string    `json:"patient_id"`
	VerifierHash   string    `json:"verifier_hash"`
	ExpiresAt      time.Time `json:"expires_at"`
	IssuedAt       time.Time `json:"issued_at"`
	FailedAttempts int64     `json:"failed_attempts"`
	Revoked        bool      `json:"revoked"`
	RevokeReason   string    `json:"revoke_reason,omitempty"`
	RevokedAt      time.Time `json:"revoked_at"`
}

// IssueKioskCredential issues a new kiosk credential with a pre-hashed verifier.
type IssueKioskCredential struct {
	CredentialID  string
	PatientID     string
	VerifierHash  string
	ExpiresAt     time.Time
	IssuedAt      time.Time
	PatientActive bool
}

// VerifyKioskCredential records the result of a constant-time credential verification.
type VerifyKioskCredential struct {
	CredentialID  string
	SecretMatches bool
	VerifiedAt    time.Time
}

// RevokeKioskCredential revokes a kiosk credential.
type RevokeKioskCredential struct {
	CredentialID string
	Reason       string
	RevokedAt    time.Time
}

// InitialKioskCredential returns the empty starting state for a KioskCredential stream.
func InitialKioskCredential(id string) KioskCredential {
	return KioskCredential{ID: id}
}

// EvolveKioskCredential applies a domain event to KioskCredential state.
func EvolveKioskCredential(s KioskCredential, ev any) KioskCredential {
	switch e := ev.(type) {
	case eventsv1.KioskCredentialIssued:
		s.ID = e.CredentialID
		s.Exists = true
		s.PatientID = e.PatientID
		s.VerifierHash = e.VerifierHash
		s.ExpiresAt = e.ExpiresAt
		s.IssuedAt = e.IssuedAt
		s.FailedAttempts = 0
		s.Revoked = false
	case eventsv1.KioskCredentialVerified:
		s.FailedAttempts = 0
	case eventsv1.KioskCredentialVerificationFailed:
		s.FailedAttempts = e.FailedAttempts
	case eventsv1.KioskCredentialRevoked:
		s.Revoked = true
		s.RevokeReason = e.Reason
		s.RevokedAt = e.RevokedAt
	}
	return s
}

// DecideIssueKioskCredential validates and emits KioskCredentialIssued.
func DecideIssueKioskCredential(s KioskCredential, cmd IssueKioskCredential) ([]any, error) {
	if !cmd.PatientActive {
		return nil, ErrPatientNotActive
	}
	if s.Exists ||
		strings.TrimSpace(cmd.CredentialID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" ||
		strings.TrimSpace(cmd.VerifierHash) == "" ||
		cmd.IssuedAt.IsZero() ||
		!cmd.ExpiresAt.After(cmd.IssuedAt) {
		return nil, ErrInvalidCredentialRequest
	}
	return []any{eventsv1.KioskCredentialIssued{
		CredentialID: cmd.CredentialID,
		PatientID:    cmd.PatientID,
		VerifierHash: cmd.VerifierHash,
		ExpiresAt:    cmd.ExpiresAt.UTC(),
		IssuedAt:     cmd.IssuedAt.UTC(),
	}}, nil
}

// DecideVerifyKioskCredential checks credential state and emits verified or failed event.
func DecideVerifyKioskCredential(s KioskCredential, cmd VerifyKioskCredential) ([]any, error) {
	if !s.Exists {
		return nil, ErrCredentialNotFound
	}
	if s.Revoked {
		return nil, ErrCredentialRevoked
	}
	verifiedAt := cmd.VerifiedAt.UTC()
	if !verifiedAt.Before(s.ExpiresAt) {
		return nil, ErrCredentialExpired
	}
	if cmd.SecretMatches {
		return []any{eventsv1.KioskCredentialVerified{
			CredentialID: s.ID,
			PatientID:    s.PatientID,
			VerifiedAt:   verifiedAt,
		}}, nil
	}
	return []any{eventsv1.KioskCredentialVerificationFailed{
		CredentialID:   s.ID,
		PatientID:      s.PatientID,
		FailedAttempts: s.FailedAttempts + 1,
		FailedAt:       verifiedAt,
	}}, nil
}

// DecideRevokeKioskCredential revokes an existing credential (idempotent if already revoked).
func DecideRevokeKioskCredential(s KioskCredential, cmd RevokeKioskCredential) ([]any, error) {
	if !s.Exists {
		return nil, ErrCredentialNotFound
	}
	if s.Revoked {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = RevokeReasonManual
	}
	return []any{eventsv1.KioskCredentialRevoked{
		CredentialID: s.ID,
		PatientID:    s.PatientID,
		Reason:       reason,
		RevokedAt:    cmd.RevokedAt.UTC(),
	}}, nil
}
