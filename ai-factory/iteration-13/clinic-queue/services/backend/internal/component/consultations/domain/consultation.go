package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
)

// Consultation lifecycle statuses.
const (
	StatusPending    = "pending"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusAborted    = "aborted"
)

// Allowed consultation outcome codes.
const (
	OutcomeCompleted            = "completed"
	OutcomeReferred             = "referred"
	OutcomeFollowUpRequired     = "follow_up_required"
	OutcomeLeftWithoutTreatment = "left_without_treatment"
)

// IsValidOutcomeCode checks whether code is an allowed consultation outcome code.
func IsValidOutcomeCode(code string) bool {
	switch code {
	case OutcomeCompleted, OutcomeReferred, OutcomeFollowUpRequired, OutcomeLeftWithoutTreatment:
		return true
	default:
		return false
	}
}

// MaxReferralSpecialtyLen is the maximum allowed rune length for a normalized referral specialty.
const MaxReferralSpecialtyLen = 64

// Consultation holds the state of the Consultation aggregate.
type Consultation struct {
	ID                string    `json:"id"`
	Exists            bool      `json:"exists"`
	QueueID           string    `json:"queue_id"`
	EntryID           string    `json:"entry_id"`
	PatientID         string    `json:"patient_id"`
	TicketNumber      string    `json:"ticket_number"`
	RoomCode          string    `json:"room_code"`
	TriagePriority    string    `json:"triage_priority,omitempty"`
	ClinicianID       string    `json:"clinician_id,omitempty"`
	Status            string    `json:"status"`
	ClinicalNotes     string    `json:"clinical_notes,omitempty"`
	OutcomeCode       string    `json:"outcome_code,omitempty"`
	OutcomeSummary    string    `json:"outcome_summary,omitempty"`
	ReferralSpecialty string    `json:"referral_specialty,omitempty"`
	ReferralNotes     string    `json:"referral_notes,omitempty"`
	AbortReason       string    `json:"abort_reason,omitempty"`
	OpenedAt          time.Time `json:"opened_at"`
	StartedAt         time.Time `json:"started_at"`
	CompletedAt       time.Time `json:"completed_at"`
	AbortedAt         time.Time `json:"aborted_at"`
}

// OpenConsultation opens a pending consultation from a called queue entry (policy-only).
type OpenConsultation struct {
	ConsultationID string
	QueueID        string
	EntryID        string
	PatientID      string
	TicketNumber   string
	RoomCode       string
	TriagePriority *string
	OpenedAt       time.Time
}

// AbortConsultation aborts a pending consultation when the queue entry is closed (policy-only).
type AbortConsultation struct {
	ConsultationID string
	Reason         string
	AbortedAt      time.Time
}

// StartConsultation starts a pending consultation.
type StartConsultation struct {
	ConsultationID string
	ClinicianID    string
	StartedAt      time.Time
}

// RecordConsultationNotes records clinical notes and optional outcome on an in-progress consultation.
type RecordConsultationNotes struct {
	ConsultationID string
	ClinicalNotes  string
	OutcomeCode    *string
	OutcomeSummary *string
	RecordedAt     time.Time
	PatientErased  bool
}

// CompleteConsultation completes an in-progress consultation with an outcome code and optional referral tracking.
type CompleteConsultation struct {
	ConsultationID    string
	OutcomeCode       *string
	ReferralSpecialty *string
	ReferralNotes     *string
	CompletedAt       time.Time
}

// InitialConsultation returns the empty starting state for a Consultation stream.
func InitialConsultation(id string) Consultation {
	return Consultation{ID: id}
}

// EvolveConsultation applies a domain event to Consultation state.
func EvolveConsultation(s Consultation, ev any) Consultation {
	switch e := ev.(type) {
	case eventsv1.ConsultationOpened:
		s.ID = e.ConsultationID
		s.Exists = true
		s.QueueID = e.QueueID
		s.EntryID = e.EntryID
		s.PatientID = e.PatientID
		s.TicketNumber = e.TicketNumber
		s.RoomCode = e.RoomCode
		s.Status = StatusPending
		s.OpenedAt = e.OpenedAt
	case eventsv2.ConsultationOpened:
		s.ID = e.ConsultationID
		s.Exists = true
		s.QueueID = e.QueueID
		s.EntryID = e.EntryID
		s.PatientID = e.PatientID
		s.TicketNumber = e.TicketNumber
		s.RoomCode = e.RoomCode
		if e.TriagePriority != nil {
			s.TriagePriority = *e.TriagePriority
		}
		s.Status = StatusPending
		s.OpenedAt = e.OpenedAt
	case eventsv1.ConsultationStarted:
		s.ClinicianID = e.ClinicianID
		s.Status = StatusInProgress
		s.StartedAt = e.StartedAt
	case eventsv1.ConsultationNotesRecorded:
		s.ClinicalNotes = e.ClinicalNotes
		if e.OutcomeCode != nil {
			s.OutcomeCode = *e.OutcomeCode
		}
		if e.OutcomeSummary != nil {
			s.OutcomeSummary = *e.OutcomeSummary
		}
	case eventsv1.ConsultationCompleted:
		s.OutcomeCode = e.OutcomeCode
		s.Status = StatusCompleted
		s.CompletedAt = e.CompletedAt
	case eventsv2.ConsultationCompleted:
		s.OutcomeCode = e.OutcomeCode
		if e.ReferralSpecialty != nil {
			s.ReferralSpecialty = *e.ReferralSpecialty
		}
		if e.ReferralNotes != nil {
			s.ReferralNotes = *e.ReferralNotes
		}
		s.Status = StatusCompleted
		s.CompletedAt = e.CompletedAt
	case eventsv1.ConsultationAborted:
		s.Status = StatusAborted
		s.AbortReason = e.Reason
		s.AbortedAt = e.AbortedAt
	}
	return s
}

// DecideOpenConsultation emits ConsultationOpened v2 deterministically keyed by entry_id.
func DecideOpenConsultation(s Consultation, cmd OpenConsultation) ([]any, error) {
	if s.Exists {
		return nil, nil
	}
	var priority *string
	if cmd.TriagePriority != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*cmd.TriagePriority))
		if trimmed != "" {
			priority = &trimmed
		}
	}
	return []any{eventsv2.ConsultationOpened{
		ConsultationID: cmd.ConsultationID,
		QueueID:        cmd.QueueID,
		EntryID:        cmd.EntryID,
		PatientID:      cmd.PatientID,
		TicketNumber:   cmd.TicketNumber,
		RoomCode:       cmd.RoomCode,
		TriagePriority: priority,
		OpenedAt:       cmd.OpenedAt.UTC(),
	}}, nil
}

// DecideAbortConsultation transitions a pending consultation to aborted (otherwise idempotent no-op).
func DecideAbortConsultation(s Consultation, cmd AbortConsultation) ([]any, error) {
	if !s.Exists || s.Status != StatusPending {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "queue_entry_closed"
	}
	return []any{eventsv1.ConsultationAborted{
		ConsultationID: s.ID,
		QueueID:        s.QueueID,
		EntryID:        s.EntryID,
		PatientID:      s.PatientID,
		Reason:         reason,
		AbortedAt:      cmd.AbortedAt.UTC(),
	}}, nil
}

// DecideStartConsultation transitions a pending consultation to in_progress.
func DecideStartConsultation(s Consultation, cmd StartConsultation) ([]any, error) {
	if !s.Exists {
		return nil, ErrConsultationNotFound
	}
	if s.Status != StatusPending {
		return nil, ErrConsultationNotPending
	}
	clinicianID := strings.TrimSpace(cmd.ClinicianID)
	return []any{eventsv1.ConsultationStarted{
		ConsultationID: s.ID,
		PatientID:      s.PatientID,
		ClinicianID:    clinicianID,
		StartedAt:      cmd.StartedAt.UTC(),
	}}, nil
}

// DecideRecordConsultationNotes validates and emits ConsultationNotesRecorded.
func DecideRecordConsultationNotes(s Consultation, cmd RecordConsultationNotes) ([]any, error) {
	if !s.Exists {
		return nil, ErrConsultationNotFound
	}
	if s.Status != StatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	if cmd.PatientErased {
		return nil, ErrPatientErased
	}
	notes := strings.TrimSpace(cmd.ClinicalNotes)
	if notes == "" {
		return nil, ErrInvalidNotes
	}
	var outcomeCode *string
	if cmd.OutcomeCode != nil {
		trimmed := strings.TrimSpace(*cmd.OutcomeCode)
		if !IsValidOutcomeCode(trimmed) {
			return nil, ErrInvalidNotes
		}
		outcomeCode = &trimmed
	}
	var outcomeSummary *string
	if cmd.OutcomeSummary != nil {
		trimmed := strings.TrimSpace(*cmd.OutcomeSummary)
		if trimmed != "" {
			outcomeSummary = &trimmed
		}
	}
	return []any{eventsv1.ConsultationNotesRecorded{
		ConsultationID: s.ID,
		PatientID:      s.PatientID,
		ClinicalNotes:  notes,
		OutcomeCode:    outcomeCode,
		OutcomeSummary: outcomeSummary,
		RecordedAt:     cmd.RecordedAt.UTC(),
	}}, nil
}

// DecideCompleteConsultation validates and emits ConsultationCompleted v2.
func DecideCompleteConsultation(s Consultation, cmd CompleteConsultation) ([]any, error) {
	if !s.Exists {
		return nil, ErrConsultationNotFound
	}
	if s.Status != StatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	code := s.OutcomeCode
	if cmd.OutcomeCode != nil && strings.TrimSpace(*cmd.OutcomeCode) != "" {
		code = strings.TrimSpace(*cmd.OutcomeCode)
	}
	if !IsValidOutcomeCode(code) {
		return nil, ErrOutcomeRequired
	}

	var specialty *string
	if cmd.ReferralSpecialty != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*cmd.ReferralSpecialty))
		if trimmed != "" {
			specialty = &trimmed
		}
	}
	var notes *string
	if cmd.ReferralNotes != nil {
		trimmed := strings.TrimSpace(*cmd.ReferralNotes)
		if trimmed != "" {
			notes = &trimmed
		}
	}

	if code == OutcomeReferred {
		if specialty == nil || utf8.RuneCountInString(*specialty) > MaxReferralSpecialtyLen {
			return nil, ErrReferralSpecialtyRequired
		}
	} else {
		if specialty != nil || notes != nil {
			return nil, ErrReferralDetailsNotAllowed
		}
	}

	return []any{eventsv2.ConsultationCompleted{
		ConsultationID:    s.ID,
		QueueID:           s.QueueID,
		EntryID:           s.EntryID,
		PatientID:         s.PatientID,
		OutcomeCode:       code,
		ReferralSpecialty: specialty,
		ReferralNotes:     notes,
		CompletedAt:       cmd.CompletedAt.UTC(),
	}}, nil
}
