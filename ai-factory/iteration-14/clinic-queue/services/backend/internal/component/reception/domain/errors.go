// Package domain contains pure aggregates, commands, sentinel errors, and
// deciders for the reception bounded context.
package domain

import "errors"

// Business refusal sentinels matching specs/reception/reception.choreo and domain.md.
var (
	// ErrInvalidPatientDetails indicates RegisterPatient received invalid input.
	ErrInvalidPatientDetails = errors.New("invalid patient details")
	// ErrDuplicatePatientIdentity indicates an active patient already shares the phone or email.
	ErrDuplicatePatientIdentity = errors.New("duplicate patient identity")
	// ErrPatientNotFound indicates ErasePatientData targeted an unknown patient.
	ErrPatientNotFound = errors.New("patient not found")
	// ErrPatientNotFoundOrErased indicates CheckInPatient targeted a missing or erased patient.
	ErrPatientNotFoundOrErased = errors.New("patient not found or erased")
	// ErrPatientAlreadyActiveInQueue indicates a patient already has a waiting or called entry.
	ErrPatientAlreadyActiveInQueue = errors.New("patient already active in queue")
	// ErrInvalidQueuePriority indicates an unsupported queue priority value.
	ErrInvalidQueuePriority = errors.New("invalid queue priority")
	// ErrKioskNormalPriorityOnly indicates a kiosk attempted to check in a non-normal priority.
	ErrKioskNormalPriorityOnly = errors.New("kiosk may only check in normal priority")
	// ErrQueueEntryNotWaiting indicates EscalateQueueEntryPriority targeted a missing or non-waiting entry.
	ErrQueueEntryNotWaiting = errors.New("queue entry not waiting")
	// ErrInvalidTriageEscalation indicates a same-tier/downgrade target or invalid escalation reason.
	ErrInvalidTriageEscalation = errors.New("invalid triage escalation")
	// ErrQueueEntryNotFound indicates an internal reference targeted an unknown queue entry.
	ErrQueueEntryNotFound = errors.New("queue entry not found")
	// ErrInvalidClinicDay indicates an unparseable clinic_day date value.
	ErrInvalidClinicDay = errors.New("invalid clinic day")
	// ErrNoWaitingPatientInQueue indicates CallNextPatient found no waiting entries.
	ErrNoWaitingPatientInQueue = errors.New("no waiting patient in queue")
	// ErrQueueEntryCannotBeCancelled indicates CancelQueueEntry targeted a terminal or missing entry.
	ErrQueueEntryCannotBeCancelled = errors.New("queue entry cannot be cancelled")
	// ErrQueueEntryMustBeCalledBeforeNoShow indicates MarkQueueEntryNoShow targeted a non-called entry.
	ErrQueueEntryMustBeCalledBeforeNoShow = errors.New("queue entry must be called before marking no-show")
	// ErrInvalidKioskCredentialParameters indicates IssueKioskCredential received invalid input.
	ErrInvalidKioskCredentialParameters = errors.New("invalid kiosk credential parameters")
	// ErrInvalidOrInactiveKioskCredential indicates verification failed without disclosing which check failed.
	ErrInvalidOrInactiveKioskCredential = errors.New("invalid or inactive kiosk credential")
)
