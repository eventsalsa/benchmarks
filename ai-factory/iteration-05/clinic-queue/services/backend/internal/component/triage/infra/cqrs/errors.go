package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/commands"
)

// ClassifyError marks triage domain refusals with both the context's public
// sentinel and command.Reject so delivery and broker layers treat them as
// deterministic rejections rather than infrastructure faults.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidCheckIn):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrInvalidCheckIn, err))
	case errors.Is(err, domain.ErrTicketAlreadyExists):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrTicketAlreadyExists, err))
	case errors.Is(err, domain.ErrPatientContactErased):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrPatientContactErased, err))
	case errors.Is(err, domain.ErrTicketNotCheckedIn):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrTicketNotCheckedIn, err))
	case errors.Is(err, domain.ErrAlreadyTriaged):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrAlreadyTriaged, err))
	case errors.Is(err, domain.ErrInvalidTriage):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrInvalidTriage, err))
	case errors.Is(err, domain.ErrInvalidErasure):
		return command.Reject(fmt.Errorf("%w: %w", commands.ErrInvalidErasure, err))
	default:
		return nil
	}
}
