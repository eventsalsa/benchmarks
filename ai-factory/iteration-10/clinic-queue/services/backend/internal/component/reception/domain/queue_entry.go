package domain

import (
	"strings"
	"time"
	"uuid"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	v2 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v2"
)

// QueueStatus enumerates valid queue entry states.
type QueueStatus string

const (
	QueueStatusNone      QueueStatus = ""
	QueueStatusWaiting   QueueStatus = "waiting"
	QueueStatusCalled    QueueStatus = "called"
	QueueStatusCancelled QueueStatus = "cancelled"
	QueueStatusNoShow    QueueStatus = "no_show"
	QueueStatusCompleted QueueStatus = "completed"
)

// QueueEntryState represents the current state of a QueueEntry aggregate.
type QueueEntryState struct {
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	QueueNumber    string
	TriageReason   string
	Priority       string
	Status         QueueStatus
	Room           string
	ConsultationID uuid.UUID
	CancelReason   string
	CheckedInAt    time.Time
	CalledAt       time.Time
	CompletedAt    time.Time
}

// CheckInPatientCommand checks a patient into the queue.
type CheckInPatientCommand struct {
	EntryID      uuid.UUID
	PatientID    uuid.UUID
	QueueNumber  string
	TriageReason string
	Priority     string
	CheckedInAt  time.Time
}

// CallPatientCommand calls a waiting patient into a room.
type CallPatientCommand struct {
	EntryID  uuid.UUID
	Room     string
	CalledAt time.Time
}

// CancelQueueEntryCommand cancels a waiting or called queue entry.
type CancelQueueEntryCommand struct {
	EntryID     uuid.UUID
	Reason      string
	CancelledAt time.Time
}

// MarkNoShowCommand marks a called patient as no-show.
type MarkNoShowCommand struct {
	EntryID  uuid.UUID
	MarkedAt time.Time
}

// CompleteQueueEntryCommand completes a called queue entry after consultation.
type CompleteQueueEntryCommand struct {
	EntryID        uuid.UUID
	ConsultationID uuid.UUID
	CompletedAt    time.Time
}

// QueueEntryInitial returns an empty QueueEntryState.
func QueueEntryInitial(_ string) QueueEntryState {
	return QueueEntryState{}
}

// QueueEntryEvolve applies a domain event to QueueEntryState.
func QueueEntryEvolve(state QueueEntryState, event any) QueueEntryState {
	switch e := event.(type) {
	case v1.PatientCheckedIn:
		state.EntryID = e.EntryID
		state.PatientID = e.PatientID
		state.QueueNumber = e.QueueNumber
		state.TriageReason = e.TriageReason
		state.Priority = e.Priority
		state.Status = QueueStatusWaiting
		state.CheckedInAt = e.CheckedInAt
	case v1.PatientCalled:
		state.Room = e.Room
		state.Status = QueueStatusCalled
		state.CalledAt = e.CalledAt
	case v2.PatientCalled:
		state.Room = e.Room
		state.Status = QueueStatusCalled
		state.CalledAt = e.CalledAt
	case v1.QueueEntryCancelled:
		state.CancelReason = e.Reason
		state.Status = QueueStatusCancelled
	case v1.PatientMarkedNoShow:
		state.Status = QueueStatusNoShow
	case v1.QueueEntryCompleted:
		state.ConsultationID = e.ConsultationID
		state.Status = QueueStatusCompleted
		state.CompletedAt = e.CompletedAt
	}
	return state
}

// DecideCheckInPatient validates and emits PatientCheckedIn.
func DecideCheckInPatient(state QueueEntryState, cmd CheckInPatientCommand) ([]any, error) {
	if state.Status != QueueStatusNone {
		return nil, ErrEntryAlreadyCheckedIn
	}
	qNum := strings.TrimSpace(cmd.QueueNumber)
	reason := strings.TrimSpace(cmd.TriageReason)
	priority := strings.ToLower(strings.TrimSpace(cmd.Priority))
	if cmd.EntryID == uuid.Nil() || cmd.PatientID == uuid.Nil() || qNum == "" || reason == "" {
		return nil, ErrInvalidQueueEntry
	}
	if priority != "normal" && priority != "urgent" {
		return nil, ErrInvalidQueueEntry
	}
	return []any{v1.PatientCheckedIn{
		EntryID:      cmd.EntryID,
		PatientID:    cmd.PatientID,
		QueueNumber:  qNum,
		TriageReason: reason,
		Priority:     priority,
		CheckedInAt:  cmd.CheckedInAt.UTC(),
	}}, nil
}

// DecideCallPatient validates and emits PatientCalled (self-contained with TriageReason).
func DecideCallPatient(state QueueEntryState, cmd CallPatientCommand) ([]any, error) {
	if state.Status == QueueStatusNone {
		return nil, ErrEntryNotFound
	}
	if state.Status != QueueStatusWaiting {
		return nil, ErrInvalidStateTransition
	}
	room := strings.TrimSpace(cmd.Room)
	if room == "" {
		return nil, ErrInvalidRoom
	}
	return []any{v2.PatientCalled{
		EntryID:      state.EntryID,
		PatientID:    state.PatientID,
		Room:         room,
		TriageReason: state.TriageReason,
		Priority:     state.Priority,
		CalledAt:     cmd.CalledAt.UTC(),
	}}, nil
}

// DecideCancelQueueEntry validates and emits QueueEntryCancelled.
func DecideCancelQueueEntry(state QueueEntryState, cmd CancelQueueEntryCommand) ([]any, error) {
	if state.Status == QueueStatusNone {
		return nil, ErrEntryNotFound
	}
	if state.Status != QueueStatusWaiting && state.Status != QueueStatusCalled {
		return nil, ErrInvalidStateTransition
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "cancelled"
	}
	return []any{v1.QueueEntryCancelled{
		EntryID:     state.EntryID,
		PatientID:   state.PatientID,
		Reason:      reason,
		CancelledAt: cmd.CancelledAt.UTC(),
	}}, nil
}

// DecideMarkNoShow validates and emits PatientMarkedNoShow.
func DecideMarkNoShow(state QueueEntryState, cmd MarkNoShowCommand) ([]any, error) {
	if state.Status == QueueStatusNone {
		return nil, ErrEntryNotFound
	}
	if state.Status != QueueStatusCalled {
		return nil, ErrInvalidStateTransition
	}
	return []any{v1.PatientMarkedNoShow{
		EntryID:   state.EntryID,
		PatientID: state.PatientID,
		MarkedAt:  cmd.MarkedAt.UTC(),
	}}, nil
}

// DecideCompleteQueueEntry validates and emits QueueEntryCompleted (idempotent for same consultation).
func DecideCompleteQueueEntry(state QueueEntryState, cmd CompleteQueueEntryCommand) ([]any, error) {
	if state.Status == QueueStatusNone {
		return nil, ErrEntryNotFound
	}
	if state.Status == QueueStatusCompleted && state.ConsultationID == cmd.ConsultationID {
		return nil, nil
	}
	if state.Status != QueueStatusCalled {
		return nil, ErrInvalidStateTransition
	}
	return []any{v1.QueueEntryCompleted{
		EntryID:        state.EntryID,
		PatientID:      state.PatientID,
		ConsultationID: cmd.ConsultationID,
		CompletedAt:    cmd.CompletedAt.UTC(),
	}}, nil
}
