package cqrs

import (
	"context"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/commands"
)

// ErasePatientHandler handles public ErasePatient commands.
type ErasePatientHandler struct {
	repo              *persistence.PatientRepository
	invalidateKeyring func()
}

// NewErasePatientHandler constructs the ErasePatient command handler.
func NewErasePatientHandler(
	repo *persistence.PatientRepository,
	invalidateKeyring func(),
) *ErasePatientHandler {
	if repo == nil {
		panic("reception cqrs: patient repository is required")
	}
	return &ErasePatientHandler{repo: repo, invalidateKeyring: invalidateKeyring}
}

// Handle erases a registered patient's sensitive PII and invalidates the
// keyring cache strictly after the erasure transaction commits.
func (h *ErasePatientHandler) Handle(ctx context.Context, cmd *commands.ErasePatient) error {
	patientID, ok := canonicalUUID(cmd.GetPatientId())
	if !ok {
		return public.ErrPatientNotFound
	}
	exec, err := h.repo.ExecuteOutcome(ctx, patientID, func(state domain.Patient) ([]any, error) {
		return domain.DecideErasePatient(state, domain.ErasePatient{
			PatientID: patientID,
			ErasedAt:  timeOrNow(cmd.GetErasedAt()),
		})
	}, persistence.PatientHooks{})
	if err != nil {
		return MapError(err)
	}
	if exec.Emitted && h.invalidateKeyring != nil {
		h.invalidateKeyring()
	}
	return nil
}
