package domain

import (
	"strings"
	"time"
	"uuid"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// KioskCredentialState represents the current state of a KioskCredential aggregate.
type KioskCredentialState struct {
	CredentialID   uuid.UUID
	KioskLabel     string
	SecretMaterial string
	KeyVersion     int64
	Issued         bool
	Revoked        bool
	RevokeReason   string
	IssuedAt       time.Time
	RotatedAt      time.Time
	RevokedAt      time.Time
}

// IssueKioskCredentialCommand issues a new kiosk credential.
type IssueKioskCredentialCommand struct {
	CredentialID   uuid.UUID
	KioskLabel     string
	SecretMaterial string
	KeyVersion     int64
	IssuedAt       time.Time
}

// RotateKioskCredentialCommand rotates an active kiosk credential's secret and key version.
type RotateKioskCredentialCommand struct {
	CredentialID   uuid.UUID
	SecretMaterial string
	KeyVersion     int64
	RotatedAt      time.Time
}

// RevokeKioskCredentialCommand permanently revokes a kiosk credential.
type RevokeKioskCredentialCommand struct {
	CredentialID uuid.UUID
	Reason       string
	RevokedAt    time.Time
}

// KioskCredentialInitial returns an empty KioskCredentialState.
func KioskCredentialInitial(_ string) KioskCredentialState {
	return KioskCredentialState{}
}

// KioskCredentialEvolve applies a domain event to KioskCredentialState.
func KioskCredentialEvolve(state KioskCredentialState, event any) KioskCredentialState {
	switch e := event.(type) {
	case v1.KioskCredentialIssued:
		state.CredentialID = e.CredentialID
		state.KioskLabel = e.KioskLabel
		state.SecretMaterial = e.SecretMaterial
		state.KeyVersion = e.KeyVersion
		state.Issued = true
		state.IssuedAt = e.IssuedAt
	case v1.KioskCredentialRotated:
		state.SecretMaterial = e.SecretMaterial
		state.KeyVersion = e.KeyVersion
		state.RotatedAt = e.RotatedAt
	case v1.KioskCredentialRevoked:
		state.Revoked = true
		state.RevokeReason = e.Reason
		state.RevokedAt = e.RevokedAt
	}
	return state
}

// DecideIssueKioskCredential validates and emits KioskCredentialIssued.
func DecideIssueKioskCredential(state KioskCredentialState, cmd IssueKioskCredentialCommand) ([]any, error) {
	if state.Issued {
		return nil, ErrCredentialExists
	}
	label := strings.TrimSpace(cmd.KioskLabel)
	secret := strings.TrimSpace(cmd.SecretMaterial)
	if cmd.CredentialID == uuid.Nil() || label == "" {
		return nil, ErrInvalidKioskLabel
	}
	if secret == "" {
		return nil, ErrInvalidCredential
	}
	kv := cmd.KeyVersion
	if kv <= 0 {
		kv = 1
	}
	return []any{v1.KioskCredentialIssued{
		CredentialID:   cmd.CredentialID,
		KioskLabel:     label,
		SecretMaterial: secret,
		KeyVersion:     kv,
		IssuedAt:       cmd.IssuedAt.UTC(),
	}}, nil
}

// DecideRotateKioskCredential validates and emits KioskCredentialRotated.
func DecideRotateKioskCredential(state KioskCredentialState, cmd RotateKioskCredentialCommand) ([]any, error) {
	if !state.Issued {
		return nil, ErrCredentialNotFound
	}
	if state.Revoked {
		return nil, ErrCredentialRevoked
	}
	secret := strings.TrimSpace(cmd.SecretMaterial)
	if secret == "" {
		return nil, ErrInvalidCredential
	}
	kv := cmd.KeyVersion
	if kv <= state.KeyVersion {
		kv = state.KeyVersion + 1
	}
	return []any{v1.KioskCredentialRotated{
		CredentialID:   state.CredentialID,
		SecretMaterial: secret,
		KeyVersion:     kv,
		RotatedAt:      cmd.RotatedAt.UTC(),
	}}, nil
}

// DecideRevokeKioskCredential validates and emits KioskCredentialRevoked.
func DecideRevokeKioskCredential(state KioskCredentialState, cmd RevokeKioskCredentialCommand) ([]any, error) {
	if !state.Issued {
		return nil, ErrCredentialNotFound
	}
	if state.Revoked {
		return nil, ErrCredentialRevoked
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "revoked"
	}
	return []any{v1.KioskCredentialRevoked{
		CredentialID: state.CredentialID,
		Reason:       reason,
		RevokedAt:    cmd.RevokedAt.UTC(),
	}}, nil
}
