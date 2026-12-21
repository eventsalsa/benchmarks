package cqrs

import (
	"context"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/commands"
)

// CallNextPatientHandler handles public CallNextPatient commands.
type CallNextPatientHandler struct {
	repo *persistence.ClinicQueueRepository
}

// NewCallNextPatientHandler constructs the CallNextPatient command handler.
func NewCallNextPatientHandler(repo *persistence.ClinicQueueRepository) *CallNextPatientHandler {
	if repo == nil {
		panic("reception cqrs: clinic queue repository is required")
	}
	return &CallNextPatientHandler{repo: repo}
}

// Handle pops the earliest waiting visit in FIFO order and calls it into room.
func (h *CallNextPatientHandler) Handle(ctx context.Context, cmd *commands.CallNextPatient) error {
	clinicID, ok := canonicalUUID(cmd.GetClinicId())
	if !ok {
		return public.ErrInvalidRoom
	}
	_, err := h.repo.Execute(ctx, clinicID, func(state domain.ClinicQueue) ([]any, error) {
		return domain.DecideCallNextPatient(state, domain.CallNextPatient{
			ClinicID: clinicID,
			Room:     cmd.GetRoom(),
			CalledAt: timeOrNow(cmd.GetCalledAt()),
		})
	}, persistence.ClinicQueueHooks{})
	return MapError(err)
}
