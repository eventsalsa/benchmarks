package http

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	receptionqueries "clinic-queue/backend/internal/component/reception/public/queries"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

// RegisterPatient dispatches RegisterPatient to the command bus.
func (h *Handler) RegisterPatient(
	ctx context.Context,
	req *ogenapi.RegisterPatientRequest,
) (ogenapi.RegisterPatientRes, error) {
	cmd := receptioncommands.RegisterPatient{
		PatientID:    req.PatientID,
		FullName:     req.FullName,
		ContactInfo:  req.ContactInfo,
		RegisteredAt: h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.RegisterPatientNoContent{}, nil
}

// UpdatePatientContact dispatches UpdatePatientContact to the command bus.
func (h *Handler) UpdatePatientContact(
	ctx context.Context,
	req *ogenapi.UpdatePatientContactRequest,
	params ogenapi.UpdatePatientContactParams,
) (ogenapi.UpdatePatientContactRes, error) {
	cmd := receptioncommands.UpdatePatientContact{
		PatientID:   params.PatientId,
		ContactInfo: req.ContactInfo,
		UpdatedAt:   h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.UpdatePatientContactNoContent{}, nil
}

// GetPatientSummary executes the patient summary query.
func (h *Handler) GetPatientSummary(
	ctx context.Context,
	params ogenapi.GetPatientSummaryParams,
) (ogenapi.GetPatientSummaryRes, error) {
	summary, err := query.Execute[receptionqueries.PatientSummary](
		ctx,
		h.queries,
		receptionqueries.GetPatientSummary{PatientID: params.PatientId},
	)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.PatientSummary{
		PatientID:   summary.PatientID,
		FullName:    summary.FullName,
		ContactInfo: summary.ContactInfo,
		Erased:      summary.Erased,
	}, nil
}

// ErasePatient dispatches ErasePatient to the command bus.
func (h *Handler) ErasePatient(
	ctx context.Context,
	params ogenapi.ErasePatientParams,
) (ogenapi.ErasePatientRes, error) {
	cmd := receptioncommands.ErasePatient{PatientID: params.PatientId, ErasedAt: h.clock().UTC()}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.ErasePatientNoContent{}, nil
}
