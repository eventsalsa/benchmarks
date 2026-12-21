package domain

import (
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

const (
	// QueueStatusWaiting marks a checked-in visit waiting to be called.
	QueueStatusWaiting = "waiting"

	// QueueStatusCalled marks a visit that has already been called into a room.
	QueueStatusCalled = "called"
)

// QueueEntry is one visit inside a clinic's waiting queue.
type QueueEntry struct {
	VisitID     string    `json:"visit_id"`
	PatientID   string    `json:"patient_id"`
	Status      string    `json:"status"`
	Room        string    `json:"room,omitempty"`
	CheckedInAt time.Time `json:"checked_in_at"`
	CalledAt    time.Time `json:"called_at,omitempty"`
}

// ClinicQueue is the aggregate state for one clinic's FIFO queue.
type ClinicQueue struct {
	ClinicID string       `json:"clinic_id"`
	Entries  []QueueEntry `json:"entries,omitempty"`
}

// InitialClinicQueue returns the empty state for a clinic queue stream.
func InitialClinicQueue(id string) ClinicQueue {
	return ClinicQueue{ClinicID: id}
}

// EvolveClinicQueue folds a reception domain event into the clinic queue state.
func EvolveClinicQueue(state ClinicQueue, event any) ClinicQueue {
	switch ev := event.(type) {
	case eventsv1.PatientCheckedIn:
		state.ClinicID = ev.ClinicID
		state.Entries = append(state.Entries, QueueEntry{
			VisitID:     ev.VisitID,
			PatientID:   ev.PatientID,
			Status:      QueueStatusWaiting,
			CheckedInAt: ev.CheckedInAt,
		})
	case eventsv1.PatientCalled:
		state.ClinicID = ev.ClinicID
		for i := range state.Entries {
			if state.Entries[i].VisitID == ev.VisitID {
				state.Entries[i].Status = QueueStatusCalled
				state.Entries[i].Room = ev.Room
				state.Entries[i].CalledAt = ev.CalledAt
				return state
			}
		}
	}
	return state
}

func (q ClinicQueue) findEntry(visitID string) (QueueEntry, bool) {
	for i := range q.Entries {
		if q.Entries[i].VisitID == visitID {
			return q.Entries[i], true
		}
	}
	return QueueEntry{}, false
}

func (q ClinicQueue) firstWaiting() (QueueEntry, bool) {
	for i := range q.Entries {
		if q.Entries[i].Status == QueueStatusWaiting {
			return q.Entries[i], true
		}
	}
	return QueueEntry{}, false
}
