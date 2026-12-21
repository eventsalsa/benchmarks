// Package domain contains the pure reception bounded-context model.
package domain

import "errors"

var (
	// ErrMissingPatientDetails indicates required registration fields were empty.
	ErrMissingPatientDetails = errors.New("missing patient details")

	// ErrPatientAlreadyRegistered indicates the patient stream is already registered.
	ErrPatientAlreadyRegistered = errors.New("patient already registered")

	// ErrInvalidCheckIn indicates required check-in identifiers were empty.
	ErrInvalidCheckIn = errors.New("invalid check-in")

	// ErrUnknownPatient indicates the patient is absent from the patient directory.
	ErrUnknownPatient = errors.New("unknown patient")

	// ErrInvalidRoom indicates the clinic identifier or room was empty.
	ErrInvalidRoom = errors.New("invalid room")

	// ErrQueueEmpty indicates no waiting visits exist in the clinic queue.
	ErrQueueEmpty = errors.New("queue is empty")
)
