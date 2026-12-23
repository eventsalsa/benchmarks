package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	eventsv2 "clinicqueue.dev/backend/internal/component/reception/domain/events/v2"
)

type QueueStatus string

const (
	QueueStatusInitial   QueueStatus = ""
	QueueStatusWaiting   QueueStatus = "Waiting"
	QueueStatusCalled    QueueStatus = "Called"
	QueueStatusCancelled QueueStatus = "Cancelled"
	QueueStatusNoShow    QueueStatus = "NoShow"
)

const (
	QueuePriorityRoutine   = "routine"
	QueuePriorityUrgent    = "urgent"
	QueuePriorityEmergency = "emergency"
)

func NormalizeQueuePriority(raw string) (string, error) {
	priority := strings.ToLower(strings.TrimSpace(raw))
	if priority == "" {
		return QueuePriorityRoutine, nil
	}
	switch priority {
	case QueuePriorityRoutine, QueuePriorityUrgent, QueuePriorityEmergency:
		return priority, nil
	default:
		return "", ErrInvalidQueuePriority
	}
}

type QueueEntryState struct {
	QueueEntryID string
	PatientID    string
	LocationID   string
	TicketNumber int64
	Status       QueueStatus
	Priority     string
	CheckedInAt  time.Time
	CalledAt     time.Time
	CancelledAt  time.Time
	NoShowAt     time.Time
}

func InitialQueueEntryState(id string) QueueEntryState {
	return QueueEntryState{QueueEntryID: id}
}

func EvolveQueueEntry(state QueueEntryState, event any) QueueEntryState {
	switch ev := event.(type) {
	case eventsv1.PatientCheckedIn:
		if state.QueueEntryID == "" {
			state.QueueEntryID = ev.QueueEntryID
		}
		state.PatientID = ev.PatientID
		state.LocationID = ev.LocationID
		state.TicketNumber = ev.TicketNumber
		state.CheckedInAt = ev.CheckedInAt
		state.Status = QueueStatusWaiting
	case eventsv1.PatientCalled:
		state.Status = QueueStatusCalled
		state.CalledAt = ev.CalledAt
		state.Priority = QueuePriorityRoutine
	case eventsv2.PatientCalled:
		state.Status = QueueStatusCalled
		state.CalledAt = ev.CalledAt
		state.Priority = ev.Priority
		if state.Priority == "" {
			state.Priority = QueuePriorityRoutine
		}
	case eventsv1.QueueEntryCancelled:
		state.Status = QueueStatusCancelled
		state.CancelledAt = ev.CancelledAt
	case eventsv1.QueueEntryMarkedNoShow:
		state.Status = QueueStatusNoShow
		state.NoShowAt = ev.MarkedAt
	}
	return state
}

func FoldQueueEntryState(id string, events []any) QueueEntryState {
	state := InitialQueueEntryState(id)
	for _, ev := range events {
		state = EvolveQueueEntry(state, ev)
	}
	return state
}

func (s QueueStatus) Active() bool {
	return s == QueueStatusWaiting || s == QueueStatusCalled
}

func (s QueueStatus) Terminal() bool {
	return s == QueueStatusCancelled || s == QueueStatusNoShow
}
