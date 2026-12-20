package domain

import (
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type ConsultationStatus string

const (
	StatusNone      ConsultationStatus = ""
	StatusStarted   ConsultationStatus = "started"
	StatusCompleted ConsultationStatus = "completed"
)

const (
	PriorityCritical = "critical"
	PriorityUrgent   = "urgent"
	PriorityStandard = "standard"
)

const (
	DispositionDischarged = "discharged"
	DispositionAdmitted   = "admitted"
	DispositionReferred   = "referred"
)

type Consultation struct {
	ConsultationID      string
	TicketID            string
	PatientID           string
	Priority            string
	StartedAt           time.Time
	Status              ConsultationStatus
	AssignedPhysicianID string
	PhysicianID         string
	Disposition         string
	CompletedAt         time.Time
}

func Initial(id string) Consultation {
	return Consultation{
		ConsultationID: id,
		Status:         StatusNone,
	}
}

func Evolve(state Consultation, event any) Consultation {
	switch ev := event.(type) {
	case eventsv1.ConsultationStarted:
		state.ConsultationID = ev.ConsultationID
		state.TicketID = ev.TicketID
		state.PatientID = ev.PatientID
		state.Priority = ev.Priority
		state.StartedAt = ev.StartedAt
		state.Status = StatusStarted
		return state
	case *eventsv1.ConsultationStarted:
		return Evolve(state, *ev)
	case eventsv1.ConsultationHandedOver:
		state.ConsultationID = ev.ConsultationID
		state.AssignedPhysicianID = ev.ToPhysicianID
		return state
	case *eventsv1.ConsultationHandedOver:
		return Evolve(state, *ev)
	case eventsv1.ConsultationCompleted:
		state.ConsultationID = ev.ConsultationID
		state.PhysicianID = ev.PhysicianID
		state.Disposition = ev.Disposition
		state.CompletedAt = ev.CompletedAt
		state.Status = StatusCompleted
		return state
	case *eventsv1.ConsultationCompleted:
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

func validDisposition(disposition string) bool {
	switch disposition {
	case DispositionDischarged, DispositionAdmitted, DispositionReferred:
		return true
	default:
		return false
	}
}
