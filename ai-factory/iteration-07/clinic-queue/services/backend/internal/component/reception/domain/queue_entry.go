package domain

import v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"

type QueueStatus string

const (
	QueueStatusWaiting   QueueStatus = "waiting"
	QueueStatusCalled    QueueStatus = "called"
	QueueStatusCancelled QueueStatus = "cancelled"
	QueueStatusNoShow    QueueStatus = "no_show"
)

// QueueEntry is the state of a queue entry stream keyed by entry_id.
type QueueEntry struct {
	EntryID     string
	PatientID   string
	Priority    string
	VisitReason string
	CheckedInAt string
	Room        string
	CalledAt    string
	ReasonCode  string
	CancelledAt string
	MarkedAt    string
	Status      QueueStatus
	CheckedIn   bool
}

func InitialQueueEntry(entryID string) QueueEntry {
	return QueueEntry{EntryID: entryID}
}

func EvolveQueueEntry(state QueueEntry, event v1.Event) QueueEntry {
	switch e := event.(type) {
	case v1.PatientCheckedIn:
		state.CheckedIn = true
		state.Status = QueueStatusWaiting
		state.PatientID = e.PatientID
		state.Priority = e.Priority
		state.VisitReason = e.VisitReason
		state.CheckedInAt = e.CheckedInAt
	case v1.PatientCalled:
		state.Status = QueueStatusCalled
		state.Room = e.Room
		state.CalledAt = e.CalledAt
	case v1.QueueEntryCancelled:
		state.Status = QueueStatusCancelled
		state.ReasonCode = e.ReasonCode
		state.CancelledAt = e.CancelledAt
	case v1.PatientMarkedNoShow:
		state.Status = QueueStatusNoShow
		state.MarkedAt = e.MarkedAt
	}
	return state
}
