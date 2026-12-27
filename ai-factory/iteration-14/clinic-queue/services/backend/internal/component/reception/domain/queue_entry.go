package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

// QueueStatus represents a queue entry's lifecycle state.
type QueueStatus string

const (
	// QueueStatusWaiting indicates the patient is waiting to be called.
	QueueStatusWaiting QueueStatus = "waiting"
	// QueueStatusCalled indicates a clinician has called the patient.
	QueueStatusCalled QueueStatus = "called"
	// QueueStatusCancelled indicates the queue entry was cancelled.
	QueueStatusCancelled QueueStatus = "cancelled"
	// QueueStatusNoShow indicates the called patient did not attend.
	QueueStatusNoShow QueueStatus = "no_show"
)

// QueuePriority represents supported queue priorities.
type QueuePriority string

const (
	// PriorityNormal is the standard triage priority.
	PriorityNormal QueuePriority = "normal"
	// PriorityStandard is the legacy Release 1 alias ranked identically to normal.
	PriorityStandard QueuePriority = "standard"
	// PriorityUrgent is prioritized ahead of normal/standard entries.
	PriorityUrgent QueuePriority = "urgent"
	// PriorityEmergency is prioritized ahead of urgent and normal/standard entries.
	PriorityEmergency QueuePriority = "emergency"
)

// MaxEscalationReasonRunes is the maximum allowed rune length for an escalation reason.
const MaxEscalationReasonRunes = 200

// PriorityRank returns the numeric triage rank (lower is higher priority).
// Legacy "standard" ranks identically to "normal".
func PriorityRank(p QueuePriority) (int, bool) {
	switch p {
	case PriorityEmergency:
		return 0, true
	case PriorityUrgent:
		return 1, true
	case PriorityNormal, PriorityStandard:
		return 2, true
	default:
		return 0, false
	}
}

// IsValidCancelReason reports whether reason is one of the allowed cancellation reason codes.
func IsValidCancelReason(reason string) bool {
	_, ok := validCancelReasons[strings.TrimSpace(reason)]
	return ok
}

// CancelReason values allowed by domain rule 11.
var validCancelReasons = map[string]struct{}{
	"patient_request": {},
	"staff_request":   {},
	"duplicate":       {},
	"other":           {},
}

// QueueEntry is the aggregate state for one clinic visit slot.
type QueueEntry struct {
	QueueEntryID                string
	PatientID                   string
	ClinicDay                   string
	QueueNumber                 int64
	Priority                    QueuePriority
	Status                      QueueStatus
	CalledBy                    *string
	CancelReason                *string
	CheckedInAt                 time.Time
	CalledAt                    *time.Time
	CancelledAt                 *time.Time
	MarkedNoShowAt              *time.Time
	SpecialistReferralRequested bool
	ReferralSpecialty           *string
	ReferralRequestedAt         *time.Time
	ReferralConsultationID      *string
	LastEscalatedFrom           *string
	LastEscalationReason        *string
	LastEscalatedBy             *string
	LastEscalatedAt             *time.Time
}

// CheckInPatient checks an active patient into a clinic day's queue.
type CheckInPatient struct {
	QueueEntryID     string
	PatientID        string
	ClinicDay        string
	QueueNumber      int64
	Priority         string
	CheckedInAt      time.Time
	PatientExists    bool
	PatientErased    bool
	HasActiveInQueue bool
	IsKiosk          bool
}

// EscalateQueueEntryPriority escalates a waiting queue entry's priority strictly upward.
type EscalateQueueEntryPriority struct {
	QueueEntryID string
	NewPriority  string
	Reason       string
	EscalatedBy  string
	EscalatedAt  time.Time
}

// CallNextPatient transitions a selected waiting entry to called.
type CallNextPatient struct {
	CalledBy string
	CalledAt time.Time
}

// CancelQueueEntry cancels a waiting or called entry.
type CancelQueueEntry struct {
	QueueEntryID string
	Reason       string
	CancelledAt  time.Time
}

// MarkQueueEntryNoShow marks a called entry as no-show.
type MarkQueueEntryNoShow struct {
	QueueEntryID string
	MarkedAt     time.Time
}

// RecordSpecialistReferral records a non-PII specialist referral notice from consultations.
type RecordSpecialistReferral struct {
	QueueEntryID      string
	PatientID         string
	ConsultationID    string
	ReferralSpecialty string
	RequestedAt       time.Time
}

// InitialQueueEntry returns an empty initial QueueEntry state.
func InitialQueueEntry(id string) QueueEntry {
	return QueueEntry{QueueEntryID: id}
}

// EvolveQueueEntry applies a queue event to state.
func EvolveQueueEntry(s QueueEntry, ev any) QueueEntry {
	switch e := ev.(type) {
	case eventsv1.PatientCheckedIn:
		s.QueueEntryID = e.QueueEntryID
		s.PatientID = e.PatientID
		s.ClinicDay = e.ClinicDay
		s.QueueNumber = e.QueueNumber
		s.Priority = QueuePriority(e.Priority)
		s.Status = QueueStatusWaiting
		s.CheckedInAt = e.CheckedInAt.UTC()
	case eventsv1.QueueEntryPriorityEscalated:
		prev := e.PreviousPriority
		reason := e.Reason
		by := e.EscalatedBy
		at := e.EscalatedAt.UTC()
		s.Priority = QueuePriority(e.NewPriority)
		s.LastEscalatedFrom = &prev
		s.LastEscalationReason = &reason
		s.LastEscalatedBy = &by
		s.LastEscalatedAt = &at
	case eventsv1.PatientCalled:
		calledBy := e.CalledBy
		calledAt := e.CalledAt.UTC()
		s.Status = QueueStatusCalled
		s.CalledBy = &calledBy
		s.CalledAt = &calledAt
	case eventsv2.PatientCalled:
		calledBy := e.CalledBy
		calledAt := e.CalledAt.UTC()
		s.Status = QueueStatusCalled
		s.CalledBy = &calledBy
		s.CalledAt = &calledAt
		if e.Priority != "" {
			s.Priority = QueuePriority(e.Priority)
		}
	case eventsv1.QueueEntryCancelled:
		reason := e.Reason
		cancelledAt := e.CancelledAt.UTC()
		s.Status = QueueStatusCancelled
		s.CancelReason = &reason
		s.CancelledAt = &cancelledAt
	case eventsv1.QueueEntryMarkedNoShow:
		markedAt := e.MarkedAt.UTC()
		s.Status = QueueStatusNoShow
		s.MarkedNoShowAt = &markedAt
	case eventsv1.SpecialistReferralRecorded:
		spec := e.ReferralSpecialty
		cid := e.ConsultationID
		at := e.RequestedAt.UTC()
		s.SpecialistReferralRequested = true
		s.ReferralSpecialty = &spec
		s.ReferralConsultationID = &cid
		s.ReferralRequestedAt = &at
	}
	return s
}

// DecideCheckInPatient validates patient eligibility, priority, kiosk restriction, and active uniqueness.
func DecideCheckInPatient(s QueueEntry, cmd CheckInPatient) ([]any, error) {
	if !cmd.PatientExists || cmd.PatientErased {
		return nil, ErrPatientNotFoundOrErased
	}
	priority := QueuePriority(strings.TrimSpace(cmd.Priority))
	rank, ok := PriorityRank(priority)
	if !ok {
		return nil, ErrInvalidQueuePriority
	}
	if cmd.IsKiosk && rank != 2 {
		return nil, ErrKioskNormalPriorityOnly
	}
	if cmd.HasActiveInQueue || s.Status != "" {
		return nil, ErrPatientAlreadyActiveInQueue
	}
	if strings.TrimSpace(cmd.QueueEntryID) == "" || strings.TrimSpace(cmd.PatientID) == "" || cmd.QueueNumber <= 0 || cmd.CheckedInAt.IsZero() {
		return nil, ErrInvalidQueuePriority
	}
	clinicDay := strings.TrimSpace(cmd.ClinicDay)
	if clinicDay == "" {
		clinicDay = cmd.CheckedInAt.UTC().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", clinicDay); err != nil {
		return nil, ErrInvalidClinicDay
	}
	return []any{eventsv1.PatientCheckedIn{
		QueueEntryID: cmd.QueueEntryID,
		PatientID:    cmd.PatientID,
		ClinicDay:    clinicDay,
		QueueNumber:  cmd.QueueNumber,
		Priority:     string(priority),
		CheckedInAt:  cmd.CheckedInAt.UTC(),
	}}, nil
}

// DecideEscalateQueueEntryPriority validates waiting state, target priority, strict upward transition, and reason.
func DecideEscalateQueueEntryPriority(s QueueEntry, cmd EscalateQueueEntryPriority) ([]any, error) {
	if s.Status != QueueStatusWaiting {
		return nil, ErrQueueEntryNotWaiting
	}
	newPriority := QueuePriority(strings.TrimSpace(cmd.NewPriority))
	newRank, ok := PriorityRank(newPriority)
	if !ok {
		return nil, ErrInvalidQueuePriority
	}
	currRank, currOK := PriorityRank(s.Priority)
	if !currOK || newRank >= currRank {
		return nil, ErrInvalidTriageEscalation
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > MaxEscalationReasonRunes {
		return nil, ErrInvalidTriageEscalation
	}
	escalatedBy := strings.TrimSpace(cmd.EscalatedBy)
	if escalatedBy == "" || cmd.EscalatedAt.IsZero() {
		return nil, ErrInvalidTriageEscalation
	}
	return []any{eventsv1.QueueEntryPriorityEscalated{
		QueueEntryID:     s.QueueEntryID,
		PatientID:        s.PatientID,
		PreviousPriority: string(s.Priority),
		NewPriority:      string(newPriority),
		Reason:           reason,
		EscalatedBy:      escalatedBy,
		EscalatedAt:      cmd.EscalatedAt.UTC(),
	}}, nil
}

// DecideCallNextPatient transitions a waiting queue entry to called, emitting PatientCalled v2.
func DecideCallNextPatient(s QueueEntry, cmd CallNextPatient) ([]any, error) {
	if s.Status != QueueStatusWaiting {
		return nil, ErrNoWaitingPatientInQueue
	}
	calledBy := strings.TrimSpace(cmd.CalledBy)
	if calledBy == "" || cmd.CalledAt.IsZero() {
		return nil, ErrNoWaitingPatientInQueue
	}
	return []any{eventsv2.PatientCalled{
		QueueEntryID: s.QueueEntryID,
		PatientID:    s.PatientID,
		CalledBy:     calledBy,
		CalledAt:     cmd.CalledAt.UTC(),
		Priority:     string(s.Priority),
	}}, nil
}

// DecideCancelQueueEntry cancels a waiting or called entry with a valid reason code.
func DecideCancelQueueEntry(s QueueEntry, cmd CancelQueueEntry) ([]any, error) {
	if s.Status != QueueStatusWaiting && s.Status != QueueStatusCalled {
		return nil, ErrQueueEntryCannotBeCancelled
	}
	reason := strings.TrimSpace(cmd.Reason)
	if _, ok := validCancelReasons[reason]; !ok {
		return nil, ErrQueueEntryCannotBeCancelled
	}
	if cmd.CancelledAt.IsZero() {
		return nil, ErrQueueEntryCannotBeCancelled
	}
	return []any{eventsv1.QueueEntryCancelled{
		QueueEntryID: s.QueueEntryID,
		PatientID:    s.PatientID,
		Reason:       reason,
		CancelledAt:  cmd.CancelledAt.UTC(),
	}}, nil
}

// DecideMarkQueueEntryNoShow marks a called entry as no-show.
func DecideMarkQueueEntryNoShow(s QueueEntry, cmd MarkQueueEntryNoShow) ([]any, error) {
	if s.Status != QueueStatusCalled {
		return nil, ErrQueueEntryMustBeCalledBeforeNoShow
	}
	if cmd.MarkedAt.IsZero() {
		return nil, ErrQueueEntryMustBeCalledBeforeNoShow
	}
	return []any{eventsv1.QueueEntryMarkedNoShow{
		QueueEntryID: s.QueueEntryID,
		PatientID:    s.PatientID,
		MarkedAt:     cmd.MarkedAt.UTC(),
	}}, nil
}

// DecideRecordSpecialistReferral records a referral notice idempotently for the same consultation_id.
func DecideRecordSpecialistReferral(s QueueEntry, cmd RecordSpecialistReferral) ([]any, error) {
	if s.Status == "" {
		return nil, ErrQueueEntryNotFound
	}
	cid := strings.TrimSpace(cmd.ConsultationID)
	spec := strings.TrimSpace(cmd.ReferralSpecialty)
	if cid == "" || spec == "" || cmd.RequestedAt.IsZero() {
		return nil, ErrInvalidQueuePriority
	}
	if s.SpecialistReferralRequested && s.ReferralConsultationID != nil && *s.ReferralConsultationID == cid {
		return nil, nil
	}
	return []any{eventsv1.SpecialistReferralRecorded{
		QueueEntryID:      s.QueueEntryID,
		PatientID:         s.PatientID,
		ConsultationID:    cid,
		ReferralSpecialty: spec,
		RequestedAt:       cmd.RequestedAt.UTC(),
	}}, nil
}
