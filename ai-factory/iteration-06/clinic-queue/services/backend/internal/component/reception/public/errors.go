// Package public exposes the reception bounded context's stdlib-only public
// contracts and error sentinels shared with delivery and infrastructure edges.
package public

import "errors"

var (
	// ErrMissingPatientDetails indicates required registration fields were empty.
	ErrMissingPatientDetails = errors.New("missing patient details")

	// ErrPatientAlreadyRegistered indicates a patient_id has already registered.
	ErrPatientAlreadyRegistered = errors.New("patient already registered")

	// ErrDuplicatePatientContact indicates the canonicalized email or phone is taken.
	ErrDuplicatePatientContact = errors.New("duplicate patient contact")

	// ErrInvalidCheckIn indicates required check-in identifiers were empty.
	ErrInvalidCheckIn = errors.New("invalid check-in")

	// ErrUnknownPatient indicates the patient is absent from the patient directory.
	ErrUnknownPatient = errors.New("unknown patient")

	// ErrInvalidRoom indicates the clinic identifier or room was empty or malformed.
	ErrInvalidRoom = errors.New("invalid room")

	// ErrInvalidClinicID indicates a malformed clinic identifier in a query.
	ErrInvalidClinicID = errors.New("invalid clinic id")

	// ErrQueueEmpty indicates no waiting visits exist in the clinic queue.
	ErrQueueEmpty = errors.New("queue is empty")

	// ErrPatientNotFound indicates no patient matches the requested lookup.
	ErrPatientNotFound = errors.New("patient not found")

	// ErrEncryptionKeyDestroyed indicates the patient's key was crypto-shredded.
	ErrEncryptionKeyDestroyed = errors.New("encryption key destroyed")
)
