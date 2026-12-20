package commands

import (
	"errors"
	"time"
)

var (
	ErrInvalidStart                 = errors.New("invalid consultation start")
	ErrConsultationNotStarted       = errors.New("consultation not started")
	ErrConsultationAlreadyCompleted = errors.New("consultation already completed")
	ErrInvalidCompletion            = errors.New("invalid consultation completion")
)

type CompleteConsultation struct {
	ConsultationID string    `json:"consultation_id"`
	PhysicianID    string    `json:"physician_id"`
	Disposition    string    `json:"disposition"`
	CompletedAt    time.Time `json:"completed_at"`
}
