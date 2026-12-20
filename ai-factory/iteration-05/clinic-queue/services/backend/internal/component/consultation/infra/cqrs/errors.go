package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/commands"
)

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidStart):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrInvalidStart, err))
	case errors.Is(err, domain.ErrConsultationNotStarted):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrConsultationNotStarted, err))
	case errors.Is(err, domain.ErrConsultationAlreadyCompleted):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrConsultationAlreadyCompleted, err))
	case errors.Is(err, domain.ErrInvalidHandover):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrInvalidHandover, err))
	case errors.Is(err, domain.ErrInvalidCompletion):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrInvalidCompletion, err))
	default:
		return nil
	}
}
