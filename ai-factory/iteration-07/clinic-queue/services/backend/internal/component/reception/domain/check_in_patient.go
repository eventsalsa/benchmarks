package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

const (
	PriorityStandard = "standard"
	PriorityUrgent   = "urgent"
)

type CheckInPatient struct {
	EntryID     string
	PatientID   string
	Priority    string
	VisitReason string
	CheckedInAt string
}

func DecideCheckInPatient(state QueueEntry, cmd CheckInPatient) ([]v1.Event, error) {
	entryID := strings.TrimSpace(cmd.EntryID)
	patientID := strings.TrimSpace(cmd.PatientID)
	priority := strings.ToLower(strings.TrimSpace(cmd.Priority))
	visitReason := strings.TrimSpace(cmd.VisitReason)
	if entryID == "" || patientID == "" {
		return nil, ErrInvalidQueueEntry
	}
	if priority != PriorityStandard && priority != PriorityUrgent {
		return nil, ErrInvalidPriority
	}
	if state.CheckedIn {
		if state.PatientID == patientID && state.Priority == priority && state.VisitReason == visitReason {
			return nil, nil
		}
		return nil, ErrQueueEntryAlreadyCheckedIn
	}
	return []v1.Event{
		v1.PatientCheckedIn{
			EntryID:     entryID,
			PatientID:   patientID,
			Priority:    priority,
			VisitReason: visitReason,
			CheckedInAt: cmd.CheckedInAt,
		},
	}, nil
}
