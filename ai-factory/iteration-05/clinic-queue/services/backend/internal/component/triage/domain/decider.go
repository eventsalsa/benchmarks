package domain

import (
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
)

type TicketStatus string

const (
	StatusNone      TicketStatus = ""
	StatusCheckedIn TicketStatus = "checked_in"
	StatusTriaged   TicketStatus = "triaged"
)

const (
	PriorityCritical = "critical"
	PriorityUrgent   = "urgent"
	PriorityStandard = "standard"
)

type TriageTicket struct {
	TicketID       string
	PatientID      string
	PatientName    string
	ContactPhone   string
	ContactErased  bool
	Complaint      string
	CheckedInAt    time.Time
	Status         TicketStatus
	Priority       string
	HeartRateBPM   int64
	TemperatureC10 int64
	AssessedBy     string
	AssessedAt     time.Time
}

func Initial(id string) TriageTicket {
	return TriageTicket{
		TicketID: id,
		Status:   StatusNone,
	}
}

func Evolve(state TriageTicket, event any) TriageTicket {
	switch ev := event.(type) {
	case eventsv1.PatientCheckedIn:
		state.TicketID = ev.TicketID
		state.PatientID = ev.PatientID
		state.PatientName = ev.PatientName
		state.ContactPhone = ev.ContactPhone
		state.Complaint = ev.Complaint
		state.CheckedInAt = ev.CheckedInAt
		state.Status = StatusCheckedIn
		return state
	case *eventsv1.PatientCheckedIn:
		return Evolve(state, *ev)
	case eventsv1.PatientTriaged:
		state.TicketID = ev.TicketID
		state.PatientID = ev.PatientID
		state.Priority = ev.Priority
		state.HeartRateBPM = ev.HeartRateBPM
		state.TemperatureC10 = ev.TemperatureC10
		state.AssessedBy = ev.AssessedBy
		state.AssessedAt = ev.AssessedAt
		state.Status = StatusTriaged
		return state
	case *eventsv1.PatientTriaged:
		return Evolve(state, *ev)
	case eventsv1.PatientContactErased:
		state.TicketID = ev.TicketID
		state.PatientID = ev.PatientID
		state.ContactErased = true
		state.ContactPhone = ""
		return state
	case *eventsv1.PatientContactErased:
		return Evolve(state, *ev)
	default:
		return state
	}
}

func validPriority(priority string) bool {
	switch priority {
	case PriorityCritical, PriorityUrgent, PriorityStandard:
		return true
	default:
		return false
	}
}
