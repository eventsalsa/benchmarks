package domain

import (
	"fmt"
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

// Queue priorities and entry statuses.
const (
	PriorityNormal    = "normal"
	PriorityUrgent    = "urgent"
	PriorityEmergency = "emergency"

	EntryStatusWaiting   = "waiting"
	EntryStatusCalled    = "called"
	EntryStatusCancelled = "cancelled"
	EntryStatusNoShow    = "no_show"
	EntryStatusCompleted = "completed"
)

// QueueEntry holds the non-PII lifecycle state of a single ticket in ClinicQueue.
type QueueEntry struct {
	EntryID           string    `json:"entry_id"`
	PatientID         string    `json:"patient_id"`
	TicketNumber      string    `json:"ticket_number"`
	Priority          string    `json:"priority"`
	EscalationReason  string    `json:"escalation_reason,omitempty"`
	Status            string    `json:"status"`
	RoomCode          string    `json:"room_code,omitempty"`
	ReferralRequested bool      `json:"referral_requested,omitempty"`
	ReferralSpecialty string    `json:"referral_specialty,omitempty"`
	Seq               int64     `json:"seq"`
	CheckedInAt       time.Time `json:"checked_in_at"`
	CalledAt          time.Time `json:"called_at"`
	ClosedAt          time.Time `json:"closed_at"`
}

// ClinicQueue holds the state of the ClinicQueue aggregate.
type ClinicQueue struct {
	ID               string                `json:"id"`
	NextSeq          int64                 `json:"next_seq"`
	NextNormalSeq    int64                 `json:"next_normal_seq"`
	NextUrgentSeq    int64                 `json:"next_urgent_seq"`
	NextEmergencySeq int64                 `json:"next_emergency_seq,omitempty"`
	Entries          map[string]QueueEntry `json:"entries"`
}

// CheckInPatient checks an active patient into a queue.
type CheckInPatient struct {
	QueueID          string
	EntryID          string
	PatientID        string
	Priority         string
	CheckedInAt      time.Time
	PatientActive    bool
	InitiatedByKiosk bool
}

// EscalateQueueEntryPriority escalates a waiting entry strictly upward in triage tier.
type EscalateQueueEntryPriority struct {
	QueueID     string
	EntryID     string
	NewPriority string
	Reason      string
	EscalatedAt time.Time
}

// CallNextPatient calls the next waiting entry (urgent before normal, FIFO by sequence).
type CallNextPatient struct {
	QueueID  string
	RoomCode string
	CalledAt time.Time
}

// CancelQueueEntry cancels a waiting or called queue entry.
type CancelQueueEntry struct {
	QueueID     string
	EntryID     string
	Reason      string
	CancelledAt time.Time
}

// RecordNoShow marks a called entry as no_show.
type RecordNoShow struct {
	QueueID  string
	EntryID  string
	MarkedAt time.Time
}

// CompleteQueueEntry transitions a called entry to completed (policy-only).
type CompleteQueueEntry struct {
	QueueID           string
	EntryID           string
	ReferralRequested bool
	ReferralSpecialty *string
	CompletedAt       time.Time
}

// InitialClinicQueue returns the empty starting state for a ClinicQueue stream.
func InitialClinicQueue(id string) ClinicQueue {
	return ClinicQueue{
		ID:      id,
		Entries: make(map[string]QueueEntry),
	}
}

// EvolveClinicQueue applies a domain event to ClinicQueue state.
func EvolveClinicQueue(s ClinicQueue, ev any) ClinicQueue {
	if s.Entries == nil {
		s.Entries = make(map[string]QueueEntry)
	}
	switch e := ev.(type) {
	case eventsv1.QueueEntryCheckedIn:
		s.ID = e.QueueID
		s.NextSeq++
		switch e.Priority {
		case PriorityEmergency:
			s.NextEmergencySeq++
		case PriorityUrgent:
			s.NextUrgentSeq++
		default:
			s.NextNormalSeq++
		}
		s.Entries[e.EntryID] = QueueEntry{
			EntryID:      e.EntryID,
			PatientID:    e.PatientID,
			TicketNumber: e.TicketNumber,
			Priority:     e.Priority,
			Status:       EntryStatusWaiting,
			Seq:          s.NextSeq,
			CheckedInAt:  e.CheckedInAt,
		}
	case eventsv1.QueueEntryPriorityEscalated:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Priority = e.NewPriority
			entry.EscalationReason = e.Reason
			s.Entries[e.EntryID] = entry
		}
	case eventsv1.QueueEntryCalled:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Status = EntryStatusCalled
			entry.RoomCode = e.RoomCode
			entry.CalledAt = e.CalledAt
			s.Entries[e.EntryID] = entry
		}
	case eventsv2.QueueEntryCalled:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Status = EntryStatusCalled
			entry.RoomCode = e.RoomCode
			entry.CalledAt = e.CalledAt
			s.Entries[e.EntryID] = entry
		}
	case eventsv1.QueueEntryCancelled:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Status = EntryStatusCancelled
			entry.ClosedAt = e.CancelledAt
			s.Entries[e.EntryID] = entry
		}
	case eventsv1.QueueEntryMarkedNoShow:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Status = EntryStatusNoShow
			entry.ClosedAt = e.MarkedAt
			s.Entries[e.EntryID] = entry
		}
	case eventsv1.QueueEntryCompleted:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Status = EntryStatusCompleted
			entry.ClosedAt = e.CompletedAt
			s.Entries[e.EntryID] = entry
		}
	case eventsv2.QueueEntryCompleted:
		if entry, ok := s.Entries[e.EntryID]; ok {
			entry.Status = EntryStatusCompleted
			entry.ReferralRequested = e.ReferralRequested
			if e.ReferralSpecialty != nil {
				entry.ReferralSpecialty = *e.ReferralSpecialty
			}
			entry.ClosedAt = e.CompletedAt
			s.Entries[e.EntryID] = entry
		}
	}
	return s
}

func priorityRank(priority string) int {
	switch priority {
	case PriorityEmergency:
		return 3
	case PriorityUrgent:
		return 2
	case PriorityNormal:
		return 1
	default:
		return 0
	}
}

func formatTicketNumber(priority string, seq int64) string {
	switch priority {
	case PriorityEmergency:
		return fmt.Sprintf("E-%03d", seq)
	case PriorityUrgent:
		return fmt.Sprintf("U-%03d", seq)
	default:
		return fmt.Sprintf("A-%03d", seq)
	}
}

// DecideCheckInPatient validates and emits QueueEntryCheckedIn.
func DecideCheckInPatient(s ClinicQueue, cmd CheckInPatient) ([]any, error) {
	priority := strings.ToLower(strings.TrimSpace(cmd.Priority))
	if cmd.InitiatedByKiosk && (priority == PriorityUrgent || priority == PriorityEmergency) {
		return nil, ErrKioskPriorityNotAllowed
	}
	if !cmd.PatientActive {
		return nil, ErrPatientNotActive
	}
	if strings.TrimSpace(cmd.QueueID) == "" ||
		strings.TrimSpace(cmd.EntryID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" ||
		priorityRank(priority) == 0 {
		return nil, ErrInvalidCheckInRequest
	}
	for _, entry := range s.Entries {
		if entry.PatientID == cmd.PatientID && (entry.Status == EntryStatusWaiting || entry.Status == EntryStatusCalled) {
			return nil, ErrPatientAlreadyCheckedIn
		}
	}
	nextNum := s.NextNormalSeq + 1
	switch priority {
	case PriorityEmergency:
		nextNum = s.NextEmergencySeq + 1
	case PriorityUrgent:
		nextNum = s.NextUrgentSeq + 1
	}
	return []any{eventsv1.QueueEntryCheckedIn{
		QueueID:      cmd.QueueID,
		EntryID:      cmd.EntryID,
		PatientID:    cmd.PatientID,
		TicketNumber: formatTicketNumber(priority, nextNum),
		Priority:     priority,
		CheckedInAt:  cmd.CheckedInAt.UTC(),
	}}, nil
}

// DecideEscalateQueueEntryPriority escalates a waiting queue entry strictly upward while preserving ticket and FIFO sequence.
func DecideEscalateQueueEntryPriority(s ClinicQueue, cmd EscalateQueueEntryPriority) ([]any, error) {
	entry, ok := s.Entries[cmd.EntryID]
	if !ok {
		return nil, ErrEntryNotFound
	}
	if entry.Status != EntryStatusWaiting {
		return nil, ErrEntryNotWaiting
	}
	newPriority := strings.ToLower(strings.TrimSpace(cmd.NewPriority))
	newRank := priorityRank(newPriority)
	if newRank == 0 || newRank <= priorityRank(entry.Priority) {
		return nil, ErrInvalidPriorityEscalation
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrInvalidEscalationReason
	}
	return []any{eventsv1.QueueEntryPriorityEscalated{
		QueueID:          s.ID,
		EntryID:          entry.EntryID,
		PatientID:        entry.PatientID,
		PreviousPriority: entry.Priority,
		NewPriority:      newPriority,
		Reason:           reason,
		EscalatedAt:      cmd.EscalatedAt.UTC(),
	}}, nil
}

// DecideCallNextPatient selects the highest-priority oldest waiting entry and emits QueueEntryCalled v2.
func DecideCallNextPatient(s ClinicQueue, cmd CallNextPatient) ([]any, error) {
	roomCode := strings.TrimSpace(cmd.RoomCode)
	if roomCode == "" {
		return nil, ErrInvalidRoomCode
	}
	var best *QueueEntry
	for _, entry := range s.Entries {
		if entry.Status != EntryStatusWaiting {
			continue
		}
		candidate := entry
		if best == nil || isHigherPriority(&candidate, best) {
			best = &candidate
		}
	}
	if best == nil {
		return nil, ErrNoWaitingPatients
	}
	priority := best.Priority
	return []any{eventsv2.QueueEntryCalled{
		QueueID:      s.ID,
		EntryID:      best.EntryID,
		PatientID:    best.PatientID,
		TicketNumber: best.TicketNumber,
		RoomCode:     roomCode,
		Priority:     &priority,
		CalledAt:     cmd.CalledAt.UTC(),
	}}, nil
}

func isHigherPriority(a, b *QueueEntry) bool {
	ra, rb := priorityRank(a.Priority), priorityRank(b.Priority)
	if ra != rb {
		return ra > rb
	}
	return a.Seq < b.Seq
}

// DecideCancelQueueEntry cancels a waiting or called entry.
func DecideCancelQueueEntry(s ClinicQueue, cmd CancelQueueEntry) ([]any, error) {
	entry, ok := s.Entries[cmd.EntryID]
	if !ok {
		return nil, ErrEntryNotFound
	}
	if entry.Status != EntryStatusWaiting && entry.Status != EntryStatusCalled {
		return nil, ErrEntryCannotBeCancelled
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "cancelled"
	}
	return []any{eventsv1.QueueEntryCancelled{
		QueueID:      s.ID,
		EntryID:      entry.EntryID,
		PatientID:    entry.PatientID,
		TicketNumber: entry.TicketNumber,
		Reason:       reason,
		CancelledAt:  cmd.CancelledAt.UTC(),
	}}, nil
}

// DecideRecordNoShow marks a called entry as no_show.
func DecideRecordNoShow(s ClinicQueue, cmd RecordNoShow) ([]any, error) {
	entry, ok := s.Entries[cmd.EntryID]
	if !ok {
		return nil, ErrEntryNotFound
	}
	if entry.Status != EntryStatusCalled {
		return nil, ErrEntryNotCalled
	}
	return []any{eventsv1.QueueEntryMarkedNoShow{
		QueueID:      s.ID,
		EntryID:      entry.EntryID,
		PatientID:    entry.PatientID,
		TicketNumber: entry.TicketNumber,
		MarkedAt:     cmd.MarkedAt.UTC(),
	}}, nil
}

// DecideCompleteQueueEntry transitions a called entry to completed (idempotent if already completed).
func DecideCompleteQueueEntry(s ClinicQueue, cmd CompleteQueueEntry) ([]any, error) {
	entry, ok := s.Entries[cmd.EntryID]
	if !ok {
		return nil, ErrEntryNotFound
	}
	if entry.Status == EntryStatusCompleted {
		return nil, nil
	}
	if entry.Status != EntryStatusCalled {
		return nil, ErrEntryNotCalled
	}
	var specialty *string
	if cmd.ReferralRequested && cmd.ReferralSpecialty != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*cmd.ReferralSpecialty))
		if trimmed != "" {
			specialty = &trimmed
		}
	}
	return []any{eventsv2.QueueEntryCompleted{
		QueueID:           s.ID,
		EntryID:           entry.EntryID,
		PatientID:         entry.PatientID,
		TicketNumber:      entry.TicketNumber,
		ReferralRequested: cmd.ReferralRequested,
		ReferralSpecialty: specialty,
		CompletedAt:       cmd.CompletedAt.UTC(),
	}}, nil
}
