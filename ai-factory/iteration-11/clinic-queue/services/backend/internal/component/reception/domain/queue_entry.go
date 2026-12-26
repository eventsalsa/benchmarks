package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// QueueStatus represents the lifecycle state of a queue entry.
type QueueStatus string

const (
	QueueStatusNone      QueueStatus = ""
	QueueStatusWaiting   QueueStatus = "waiting"
	QueueStatusCalled    QueueStatus = "called"
	QueueStatusCancelled QueueStatus = "cancelled"
	QueueStatusNoShow    QueueStatus = "no_show"
	QueueStatusCompleted QueueStatus = "completed"
)

// QueueEntryState holds the event-sourced state of a queue entry.
type QueueEntryState struct {
	EntryID            uuid.UUID
	PatientID          uuid.UUID
	TicketNumber       int64
	Status             QueueStatus
	Room               string
	ReasonForVisit     string
	CancellationReason string
	CheckedInAt        time.Time
	CalledAt           time.Time
	CancelledAt        time.Time
	NoShowAt           time.Time
	CompletedAt        time.Time
}

// InitialQueueEntry constructs the empty initial state for a queue entry stream.
func InitialQueueEntry(id string) QueueEntryState {
	parsed, _ := uuid.Parse(id)
	return QueueEntryState{EntryID: parsed}
}

// EvolveQueueEntry applies a queue entry domain event to QueueEntryState.
func EvolveQueueEntry(s QueueEntryState, ev any) QueueEntryState {
	switch e := ev.(type) {
	case eventsv1.PatientCheckedIn:
		s.EntryID = e.EntryID
		s.PatientID = e.PatientID
		s.TicketNumber = e.TicketNumber
		s.ReasonForVisit = e.ReasonForVisit
		s.Status = QueueStatusWaiting
		s.CheckedInAt = e.CheckedInAt
	case eventsv1.PatientCalled:
		s.Status = QueueStatusCalled
		s.Room = e.Room
		s.CalledAt = e.CalledAt
	case eventsv1.QueueEntryCancelled:
		s.Status = QueueStatusCancelled
		s.CancellationReason = e.Reason
		s.CancelledAt = e.CancelledAt
	case eventsv1.QueueEntryMarkedNoShow:
		s.Status = QueueStatusNoShow
		s.NoShowAt = e.MarkedAt
	case eventsv1.QueueEntryCompleted:
		s.Status = QueueStatusCompleted
		s.CompletedAt = e.CompletedAt
	}
	return s
}
