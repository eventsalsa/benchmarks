package domain

import "clinic-queue/backend/internal/component/reception/domain/events/v1"

// QueueEntryState is the folded state of a clinic queue entry.
type QueueEntryState struct {
	QueueEntryID string `json:"queue_entry_id"`
	PatientID    string `json:"patient_id"`
	DisplayName  string `json:"display_name"`
	Reason       string `json:"reason"`
	Room         string `json:"room"`
	CheckedIn    bool   `json:"checked_in"`
	Called       bool   `json:"called"`
	Cancelled    bool   `json:"cancelled"`
	NoShow       bool   `json:"no_show"`
}

// InitialQueueEntry returns the empty queue entry aggregate state for a stream ID.
func InitialQueueEntry(streamID string) QueueEntryState {
	return QueueEntryState{QueueEntryID: streamID}
}

// EvolveQueueEntry folds a reception event into the queue entry aggregate state.
func EvolveQueueEntry(state QueueEntryState, event v1.Event) QueueEntryState {
	switch ev := event.(type) {
	case v1.PatientCheckedIn:
		state.PatientID = ev.PatientID
		state.DisplayName = ev.DisplayName
		state.Reason = ev.Reason
		state.Room = ""
		state.CheckedIn = true
		state.Called = false
		state.Cancelled = false
		state.NoShow = false
	case v1.PatientCalled:
		state.Room = ev.Room
		state.DisplayName = ev.DisplayName
		state.Called = true
	case v1.CheckInCancelled:
		state.Cancelled = true
	case v1.PatientMarkedNoShow:
		state.NoShow = true
	}
	return state
}
