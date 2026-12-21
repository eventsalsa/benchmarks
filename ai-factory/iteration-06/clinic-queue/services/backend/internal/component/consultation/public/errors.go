// Package public exposes the consultation bounded context's stdlib-only public
// contracts and error sentinels shared with delivery and infrastructure edges.
package public

import "errors"

var (
	// ErrConsultationNotFound indicates no opened consultation exists for the id.
	ErrConsultationNotFound = errors.New("consultation not found")

	// ErrMissingClinicalNotes indicates the trimmed clinical notes were empty.
	ErrMissingClinicalNotes = errors.New("missing clinical notes")

	// ErrEncryptionKeyDestroyed indicates the patient's key was crypto-shredded.
	ErrEncryptionKeyDestroyed = errors.New("encryption key destroyed")
)
