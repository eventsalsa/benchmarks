// Package public exposes versioned consultations contracts, topics, and boundary sentinel errors.
package public

import "errors"

// Compact coarse boundary sentinels mapped from internal domain errors in consultations/infra/cqrs.
var (
	ErrInvalidInput             = errors.New("consultations: invalid input")
	ErrConsultationNotFound     = errors.New("consultations: consultation not found")
	ErrInvalidConsultationState = errors.New("consultations: invalid consultation state transition")
	ErrPatientErased            = errors.New("consultations: patient data erased")
)
