package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
)

// ConsultationStatus represents a consultation's lifecycle state.
type ConsultationStatus string

const (
	// ConsultationStatusAwaitingStart indicates the patient was called and awaits start.
	ConsultationStatusAwaitingStart ConsultationStatus = "awaiting_start"
	// ConsultationStatusInProgress indicates the consultation has started.
	ConsultationStatusInProgress ConsultationStatus = "in_progress"
	// ConsultationStatusCompleted indicates the consultation is complete.
	ConsultationStatusCompleted ConsultationStatus = "completed"
)

var validOutcomeCodes = map[string]struct{}{
	"resolved":               {},
	"follow_up_required":     {},
	"referred":               {},
	"left_before_completion": {},
}

var validReferralSpecialties = map[string]struct{}{
	"cardiology":      {},
	"orthopedics":     {},
	"neurology":       {},
	"dermatology":     {},
	"pediatrics":      {},
	"psychiatry":      {},
	"general_surgery": {},
	"other":           {},
}

// IsValidReferralSpecialty reports whether specialty is in the allowed referral specialty set.
func IsValidReferralSpecialty(specialty string) bool {
	_, ok := validReferralSpecialties[strings.TrimSpace(specialty)]
	return ok
}

// Consultation is the aggregate state for one clinical consultation visit.
type Consultation struct {
	ConsultationID    string
	QueueEntryID      string
	PatientID         string
	TriagePriority    *string
	Status            ConsultationStatus
	CalledBy          string
	ClinicianID       *string
	OutcomeCode       *string
	OutcomeSummary    *string
	ReferralSpecialty *string
	ReferralNotes     *string
	CalledAt          time.Time
	StartedAt         *time.Time
	CompletedAt       *time.Time
}

// PrepareConsultation is the internal policy-driven command creating an awaiting consultation.
type PrepareConsultation struct {
	ConsultationID string
	QueueEntryID   string
	PatientID      string
	CalledBy       string
	CalledAt       time.Time
	TriagePriority *string
}

// StartConsultation transitions an awaiting consultation to in_progress.
type StartConsultation struct {
	ConsultationID string
	ClinicianID    string
	StartedAt      time.Time
}

// RecordConsultationNote records an encrypted clinical note during an in-progress consultation.
type RecordConsultationNote struct {
	ConsultationID string
	NoteID         string
	ClinicianID    string
	NoteText       string
	RecordedAt     time.Time
	PatientErased  bool
}

// RecordConsultationOutcome records or updates the outcome code and optional encrypted summary.
type RecordConsultationOutcome struct {
	ConsultationID string
	ClinicianID    string
	OutcomeCode    string
	OutcomeSummary *string
	RecordedAt     time.Time
	PatientErased  bool
}

// CompleteConsultation completes an in-progress consultation that has an outcome recorded.
type CompleteConsultation struct {
	ConsultationID    string
	ClinicianID       string
	CompletedAt       time.Time
	ReferralSpecialty *string
	ReferralNotes     *string
	PatientErased     bool
}

// InitialConsultation returns an empty initial Consultation state.
func InitialConsultation(id string) Consultation {
	return Consultation{ConsultationID: id}
}

// EvolveConsultation applies a consultation domain event to state.
func EvolveConsultation(s Consultation, ev any) Consultation {
	switch e := ev.(type) {
	case eventsv1.ConsultationPrepared:
		s.ConsultationID = e.ConsultationID
		s.QueueEntryID = e.QueueEntryID
		s.PatientID = e.PatientID
		s.Status = ConsultationStatusAwaitingStart
		s.CalledBy = e.CalledBy
		s.CalledAt = e.CalledAt.UTC()
	case eventsv2.ConsultationPrepared:
		s.ConsultationID = e.ConsultationID
		s.QueueEntryID = e.QueueEntryID
		s.PatientID = e.PatientID
		s.Status = ConsultationStatusAwaitingStart
		s.CalledBy = e.CalledBy
		s.CalledAt = e.CalledAt.UTC()
		if e.TriagePriority != nil {
			p := *e.TriagePriority
			s.TriagePriority = &p
		} else {
			s.TriagePriority = nil
		}
	case eventsv1.ConsultationStarted:
		clinician := e.ClinicianID
		started := e.StartedAt.UTC()
		s.Status = ConsultationStatusInProgress
		s.ClinicianID = &clinician
		s.StartedAt = &started
	case eventsv1.ConsultationOutcomeRecorded:
		code := e.OutcomeCode
		s.OutcomeCode = &code
		if e.OutcomeSummary != nil {
			summary := *e.OutcomeSummary
			s.OutcomeSummary = &summary
		} else {
			s.OutcomeSummary = nil
		}
	case eventsv1.ConsultationCompleted:
		completed := e.CompletedAt.UTC()
		clinician := e.ClinicianID
		s.Status = ConsultationStatusCompleted
		s.ClinicianID = &clinician
		s.CompletedAt = &completed
	case eventsv2.ConsultationCompleted:
		completed := e.CompletedAt.UTC()
		clinician := e.ClinicianID
		s.Status = ConsultationStatusCompleted
		s.ClinicianID = &clinician
		s.CompletedAt = &completed
		if e.ReferralSpecialty != nil {
			spec := *e.ReferralSpecialty
			s.ReferralSpecialty = &spec
		} else {
			s.ReferralSpecialty = nil
		}
		if e.ReferralNotes != nil {
			notes := *e.ReferralNotes
			s.ReferralNotes = &notes
		} else {
			s.ReferralNotes = nil
		}
	case eventsv1.ReferralRequested:
		spec := e.ReferralSpecialty
		s.ReferralSpecialty = &spec
	}
	return s
}

// DecidePrepareConsultation creates a consultation idempotently for a queue_entry_id.
func DecidePrepareConsultation(s Consultation, cmd PrepareConsultation) ([]any, error) {
	if s.Status != "" {
		return nil, nil
	}
	if strings.TrimSpace(cmd.ConsultationID) == "" ||
		strings.TrimSpace(cmd.QueueEntryID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" ||
		strings.TrimSpace(cmd.CalledBy) == "" ||
		cmd.CalledAt.IsZero() {
		return nil, ErrInvalidConsultationInput
	}
	var priority *string
	if cmd.TriagePriority != nil {
		trimmed := strings.TrimSpace(*cmd.TriagePriority)
		if trimmed != "" {
			priority = &trimmed
		}
	}
	return []any{eventsv2.ConsultationPrepared{
		ConsultationID: cmd.ConsultationID,
		QueueEntryID:   cmd.QueueEntryID,
		PatientID:      cmd.PatientID,
		CalledBy:       strings.TrimSpace(cmd.CalledBy),
		CalledAt:       cmd.CalledAt.UTC(),
		TriagePriority: priority,
	}}, nil
}

// DecideStartConsultation transitions strictly from awaiting_start to in_progress.
func DecideStartConsultation(s Consultation, cmd StartConsultation) ([]any, error) {
	if s.Status != ConsultationStatusAwaitingStart {
		return nil, ErrConsultationNotAwaitingStart
	}
	clinician := strings.TrimSpace(cmd.ClinicianID)
	if clinician == "" || cmd.StartedAt.IsZero() {
		return nil, ErrInvalidConsultationInput
	}
	return []any{eventsv1.ConsultationStarted{
		ConsultationID: s.ConsultationID,
		QueueEntryID:   s.QueueEntryID,
		PatientID:      s.PatientID,
		ClinicianID:    clinician,
		StartedAt:      cmd.StartedAt.UTC(),
	}}, nil
}

// DecideRecordConsultationNote requires in_progress status, non-erased patient, and non-empty text.
func DecideRecordConsultationNote(s Consultation, cmd RecordConsultationNote) ([]any, error) {
	if s.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	if cmd.PatientErased {
		return nil, ErrPatientPersonalDataErased
	}
	noteText := strings.TrimSpace(cmd.NoteText)
	clinician := strings.TrimSpace(cmd.ClinicianID)
	if noteText == "" || clinician == "" || strings.TrimSpace(cmd.NoteID) == "" || cmd.RecordedAt.IsZero() {
		return nil, ErrInvalidConsultationInput
	}
	return []any{eventsv1.ConsultationNoteRecorded{
		ConsultationID: s.ConsultationID,
		PatientID:      s.PatientID,
		ClinicianID:    clinician,
		NoteText:       noteText,
		RecordedAt:     cmd.RecordedAt.UTC(),
	}}, nil
}

// DecideRecordConsultationOutcome requires in_progress status, non-erased patient, and allowed outcome code.
func DecideRecordConsultationOutcome(s Consultation, cmd RecordConsultationOutcome) ([]any, error) {
	if s.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	if cmd.PatientErased {
		return nil, ErrPatientPersonalDataErased
	}
	code := strings.TrimSpace(cmd.OutcomeCode)
	if _, ok := validOutcomeCodes[code]; !ok {
		return nil, ErrInvalidOutcomeCode
	}
	clinician := strings.TrimSpace(cmd.ClinicianID)
	if clinician == "" || cmd.RecordedAt.IsZero() {
		return nil, ErrInvalidConsultationInput
	}
	var summary *string
	if cmd.OutcomeSummary != nil {
		trimmed := strings.TrimSpace(*cmd.OutcomeSummary)
		if trimmed != "" {
			summary = &trimmed
		}
	}
	return []any{eventsv1.ConsultationOutcomeRecorded{
		ConsultationID: s.ConsultationID,
		PatientID:      s.PatientID,
		ClinicianID:    clinician,
		OutcomeCode:    code,
		OutcomeSummary: summary,
		RecordedAt:     cmd.RecordedAt.UTC(),
	}}, nil
}

// DecideCompleteConsultation requires in_progress status and an already-recorded outcome code.
// For outcome_code "referred", referral_specialty is required (from allowlist) and referral_notes
// is optional and rejected when the patient is erased. For non-referred outcomes, referral fields are disallowed.
func DecideCompleteConsultation(s Consultation, cmd CompleteConsultation) ([]any, error) {
	if s.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	if s.OutcomeCode == nil || strings.TrimSpace(*s.OutcomeCode) == "" {
		return nil, ErrOutcomeRequiredBeforeCompletion
	}
	clinician := strings.TrimSpace(cmd.ClinicianID)
	if clinician == "" || cmd.CompletedAt.IsZero() {
		return nil, ErrInvalidConsultationInput
	}

	var refSpec *string
	if cmd.ReferralSpecialty != nil {
		trimmed := strings.TrimSpace(*cmd.ReferralSpecialty)
		if trimmed != "" {
			refSpec = &trimmed
		}
	}
	var refNotes *string
	if cmd.ReferralNotes != nil {
		trimmed := strings.TrimSpace(*cmd.ReferralNotes)
		if trimmed != "" {
			refNotes = &trimmed
		}
	}

	completedAt := cmd.CompletedAt.UTC()
	if *s.OutcomeCode == "referred" {
		if refSpec == nil || !IsValidReferralSpecialty(*refSpec) {
			return nil, ErrInvalidReferralDetails
		}
		if refNotes != nil && cmd.PatientErased {
			return nil, ErrPatientPersonalDataErased
		}
		return []any{
			eventsv2.ConsultationCompleted{
				ConsultationID:    s.ConsultationID,
				QueueEntryID:      s.QueueEntryID,
				PatientID:         s.PatientID,
				ClinicianID:       clinician,
				OutcomeCode:       *s.OutcomeCode,
				ReferralSpecialty: refSpec,
				ReferralNotes:     refNotes,
				CompletedAt:       completedAt,
			},
			eventsv1.ReferralRequested{
				ConsultationID:    s.ConsultationID,
				QueueEntryID:      s.QueueEntryID,
				PatientID:         s.PatientID,
				ReferralSpecialty: *refSpec,
				RequestedBy:       clinician,
				RequestedAt:       completedAt,
			},
		}, nil
	}

	if refSpec != nil || refNotes != nil {
		return nil, ErrInvalidReferralDetails
	}
	return []any{
		eventsv2.ConsultationCompleted{
			ConsultationID: s.ConsultationID,
			QueueEntryID:   s.QueueEntryID,
			PatientID:      s.PatientID,
			ClinicianID:    clinician,
			OutcomeCode:    *s.OutcomeCode,
			CompletedAt:    completedAt,
		},
	}, nil
}
