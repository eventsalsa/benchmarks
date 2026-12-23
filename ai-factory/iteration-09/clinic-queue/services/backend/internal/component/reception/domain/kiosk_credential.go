package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type KioskCredentialState struct {
	CredentialID string
	KioskID      string
	LocationID   string
	SecretHash   string
	KeyVersion   int64
	IssuedAt     time.Time
	RotatedAt    time.Time
	Exists       bool
}

func InitialKioskCredentialState(id string) KioskCredentialState {
	return KioskCredentialState{CredentialID: id}
}

func EvolveKioskCredential(state KioskCredentialState, event any) KioskCredentialState {
	switch ev := event.(type) {
	case eventsv1.KioskCredentialIssued:
		if state.CredentialID == "" {
			state.CredentialID = ev.CredentialID
		}
		state.KioskID = ev.KioskID
		state.LocationID = ev.LocationID
		state.SecretHash = ev.SecretHash
		state.KeyVersion = ev.KeyVersion
		state.IssuedAt = ev.IssuedAt
		state.Exists = true
	case eventsv1.KioskCredentialRotated:
		state.SecretHash = ev.SecretHash
		state.KeyVersion = ev.KeyVersion
		state.RotatedAt = ev.RotatedAt
		state.Exists = true
	}
	return state
}

func FoldKioskCredentialState(id string, events []any) KioskCredentialState {
	state := InitialKioskCredentialState(id)
	for _, ev := range events {
		state = EvolveKioskCredential(state, ev)
	}
	return state
}
