package domain

import "errors"

var (
	ErrInvalidStart                 = errors.New("invalid consultation start")
	ErrConsultationNotStarted       = errors.New("consultation not started")
	ErrConsultationAlreadyCompleted = errors.New("consultation already completed")
	ErrInvalidHandover              = errors.New("invalid handover")
	ErrInvalidCompletion            = errors.New("invalid consultation completion")
)
