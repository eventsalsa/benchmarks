package domain

import "clinic-queue/backend/internal/component/reception/domain/events/v1"

// KioskTokenState is the folded state of a self-service kiosk operational credential.
type KioskTokenState struct {
	KioskID string `json:"kiosk_id"`
	Token   string `json:"token"`
	Active  bool   `json:"active"`
	Purged  bool   `json:"purged"`
}

// InitialKioskToken returns the empty kiosk token aggregate state for a stream ID.
func InitialKioskToken(streamID string) KioskTokenState {
	return KioskTokenState{KioskID: streamID}
}

// EvolveKioskToken folds a reception event into the kiosk token aggregate state.
func EvolveKioskToken(state KioskTokenState, event v1.Event) KioskTokenState {
	switch ev := event.(type) {
	case v1.KioskTokenIssued:
		state.Token = ev.Token
		state.Active = true
		state.Purged = false
	case v1.KioskTokenRotated:
		state.Token = ev.Token
	case v1.KioskTokenPurged:
		state.Token = ""
		state.Active = false
		state.Purged = true
	}
	return state
}
