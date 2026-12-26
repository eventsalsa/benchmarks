package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

// ClinicQueueStreamType is the event-store stream type for ClinicQueue aggregates.
const ClinicQueueStreamType = "ClinicQueue"

// Ticket status values.
const (
	TicketStatusWaiting   = "waiting"
	TicketStatusCalled    = "called"
	TicketStatusCancelled = "cancelled"
	TicketStatusNoShow    = "no_show"
)

// Ticket priority tier values.
const (
	PriorityRoutine   = "routine"
	PriorityUrgent    = "urgent"
	PriorityEmergency = "emergency"
)

// NormalizePriority trims and validates a priority tier, defaulting empty input to routine.
func NormalizePriority(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return PriorityRoutine, nil
	}
	switch p {
	case PriorityRoutine, PriorityUrgent, PriorityEmergency:
		return p, nil
	default:
		return "", ErrInvalidPriority
	}
}

// PriorityRank returns the sort rank for a priority tier (lower is called first).
func PriorityRank(priority string) int {
	switch priority {
	case PriorityEmergency:
		return 0
	case PriorityUrgent:
		return 1
	default:
		return 2
	}
}

// QueueTicket holds the state of one ticket in a daily priority clinic queue.
type QueueTicket struct {
	TicketID       uuid.UUID
	PatientID      uuid.UUID
	SequenceNumber int64
	Priority       string
	Status         string
	Reason         string
	CheckedInAt    time.Time
	CalledAt       time.Time
	CancelledAt    time.Time
	NoShowAt       time.Time
}

// ClinicQueue is the event-sourced state for one daily FIFO queue (keyed by YYYY-MM-DD).
type ClinicQueue struct {
	QueueDate string
	NextSeq   int64
	Tickets   []QueueTicket
}

// InitialClinicQueue returns the initial state for a ClinicQueue stream.
func InitialClinicQueue(id string) ClinicQueue {
	return ClinicQueue{
		QueueDate: id,
		NextSeq:   1,
	}
}

// EvolveClinicQueue applies a reception domain event to ClinicQueue state.
func EvolveClinicQueue(state ClinicQueue, event any) ClinicQueue {
	switch ev := event.(type) {
	case eventsv1.PatientCheckedIn:
		state.QueueDate = ev.QueueDate
		state.Tickets = append(state.Tickets, QueueTicket{
			TicketID:       ev.TicketID,
			PatientID:      ev.PatientID,
			SequenceNumber: ev.SequenceNumber,
			Priority:       PriorityRoutine,
			Status:         TicketStatusWaiting,
			CheckedInAt:    ev.CheckedInAt,
		})
		if ev.SequenceNumber >= state.NextSeq {
			state.NextSeq = ev.SequenceNumber + 1
		}
	case eventsv2.PatientCheckedIn:
		priority := ev.Priority
		if priority == "" {
			priority = PriorityRoutine
		}
		state.QueueDate = ev.QueueDate
		state.Tickets = append(state.Tickets, QueueTicket{
			TicketID:       ev.TicketID,
			PatientID:      ev.PatientID,
			SequenceNumber: ev.SequenceNumber,
			Priority:       priority,
			Status:         TicketStatusWaiting,
			CheckedInAt:    ev.CheckedInAt,
		})
		if ev.SequenceNumber >= state.NextSeq {
			state.NextSeq = ev.SequenceNumber + 1
		}
	case eventsv1.PatientCalled:
		for i := range state.Tickets {
			if state.Tickets[i].TicketID == ev.TicketID {
				state.Tickets[i].Status = TicketStatusCalled
				state.Tickets[i].CalledAt = ev.CalledAt
				break
			}
		}
	case eventsv1.TicketCancelled:
		for i := range state.Tickets {
			if state.Tickets[i].TicketID == ev.TicketID {
				state.Tickets[i].Status = TicketStatusCancelled
				state.Tickets[i].Reason = ev.Reason
				state.Tickets[i].CancelledAt = ev.CancelledAt
				break
			}
		}
	case eventsv1.TicketNoShowRecorded:
		for i := range state.Tickets {
			if state.Tickets[i].TicketID == ev.TicketID {
				state.Tickets[i].Status = TicketStatusNoShow
				state.Tickets[i].NoShowAt = ev.RecordedAt
				break
			}
		}
	}
	return state
}

// CheckInPatient command payload.
type CheckInPatient struct {
	QueueDate     string
	TicketID      uuid.UUID
	PatientID     uuid.UUID
	Priority      string
	CheckedInAt   time.Time
	PatientExists bool
	PatientErased bool
}

// DecideCheckInPatient validates invariants and emits PatientCheckedIn v2.
func DecideCheckInPatient(state ClinicQueue, cmd CheckInPatient) ([]any, error) {
	if !isValidQueueDate(cmd.QueueDate) {
		return nil, ErrInvalidQueueDate
	}
	if cmd.TicketID == uuid.Nil() || cmd.PatientID == uuid.Nil() {
		return nil, ErrInvalidPatientDetails
	}
	priority, err := NormalizePriority(cmd.Priority)
	if err != nil {
		return nil, err
	}
	if !cmd.PatientExists {
		return nil, ErrPatientNotFound
	}
	if cmd.PatientErased {
		return nil, ErrPatientErased
	}
	for _, t := range state.Tickets {
		if t.PatientID == cmd.PatientID && (t.Status == TicketStatusWaiting || t.Status == TicketStatusCalled) {
			return nil, ErrPatientAlreadyActive
		}
	}
	seq := state.NextSeq
	if seq < 1 {
		seq = 1
	}
	return []any{
		eventsv2.PatientCheckedIn{
			QueueDate:      cmd.QueueDate,
			TicketID:       cmd.TicketID,
			PatientID:      cmd.PatientID,
			SequenceNumber: seq,
			Priority:       priority,
			CheckedInAt:    cmd.CheckedInAt.UTC(),
		},
	}, nil
}

// CallNextPatient command payload.
type CallNextPatient struct {
	QueueDate string
	CalledAt  time.Time
}

// DecideCallNextPatient calls the highest-priority waiting ticket, breaking ties by lowest sequence_number.
func DecideCallNextPatient(state ClinicQueue, cmd CallNextPatient) ([]any, error) {
	if !isValidQueueDate(cmd.QueueDate) {
		return nil, ErrInvalidQueueDate
	}
	bestIdx := -1
	for i, t := range state.Tickets {
		if t.Status != TicketStatusWaiting {
			continue
		}
		if bestIdx == -1 {
			bestIdx = i
			continue
		}
		best := state.Tickets[bestIdx]
		tRank := PriorityRank(t.Priority)
		bRank := PriorityRank(best.Priority)
		if tRank < bRank || (tRank == bRank && t.SequenceNumber < best.SequenceNumber) {
			bestIdx = i
		}
	}
	if bestIdx == -1 {
		return nil, ErrQueueEmpty
	}
	ticket := state.Tickets[bestIdx]
	return []any{
		eventsv1.PatientCalled{
			QueueDate: cmd.QueueDate,
			TicketID:  ticket.TicketID,
			PatientID: ticket.PatientID,
			CalledAt:  cmd.CalledAt.UTC(),
		},
	}, nil
}

// CancelTicket command payload.
type CancelTicket struct {
	QueueDate   string
	TicketID    uuid.UUID
	Reason      string
	CancelledAt time.Time
}

// DecideCancelTicket cancels a waiting or called ticket with a non-empty reason.
func DecideCancelTicket(state ClinicQueue, cmd CancelTicket) ([]any, error) {
	if !isValidQueueDate(cmd.QueueDate) {
		return nil, ErrInvalidQueueDate
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrInvalidReason
	}
	for _, t := range state.Tickets {
		if t.TicketID != cmd.TicketID {
			continue
		}
		if t.Status != TicketStatusWaiting && t.Status != TicketStatusCalled {
			return nil, ErrTicketNotCancellable
		}
		return []any{
			eventsv1.TicketCancelled{
				QueueDate:   cmd.QueueDate,
				TicketID:    t.TicketID,
				PatientID:   t.PatientID,
				Reason:      reason,
				CancelledAt: cmd.CancelledAt.UTC(),
			},
		}, nil
	}
	return nil, ErrTicketNotFound
}

// RecordNoShow command payload.
type RecordNoShow struct {
	QueueDate  string
	TicketID   uuid.UUID
	RecordedAt time.Time
}

// DecideRecordNoShow transitions a called ticket to no_show.
func DecideRecordNoShow(state ClinicQueue, cmd RecordNoShow) ([]any, error) {
	if !isValidQueueDate(cmd.QueueDate) {
		return nil, ErrInvalidQueueDate
	}
	for _, t := range state.Tickets {
		if t.TicketID != cmd.TicketID {
			continue
		}
		if t.Status != TicketStatusCalled {
			return nil, ErrTicketNotCalled
		}
		return []any{
			eventsv1.TicketNoShowRecorded{
				QueueDate:  cmd.QueueDate,
				TicketID:   t.TicketID,
				PatientID:  t.PatientID,
				RecordedAt: cmd.RecordedAt.UTC(),
			},
		}, nil
	}
	return nil, ErrTicketNotFound
}

func isValidQueueDate(d string) bool {
	if len(d) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}
