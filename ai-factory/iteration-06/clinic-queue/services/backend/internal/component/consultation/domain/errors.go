// Package domain contains the pure consultation bounded-context model.
package domain

import "errors"

var (
	// ErrConsultationNotFound indicates no opened consultation exists yet.
	ErrConsultationNotFound = errors.New("consultation not found")

	// ErrMissingClinicalNotes indicates the trimmed clinical notes were empty.
	ErrMissingClinicalNotes = errors.New("missing clinical notes")
)
