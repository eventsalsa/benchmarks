package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"

	receptionCommands "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

func (h *Handler) RegisterPatient(ctx context.Context, req *gen.RegisterPatientRequest) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.RegisterPatientV1{
		PatientID:    req.PatientID,
		FullName:     req.FullName,
		Email:        req.Email,
		Phone:        req.Phone,
		DateOfBirth:  req.DateOfBirth,
		RegisteredAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: req.PatientID}, nil
}

func (h *Handler) GetPatient(ctx context.Context, params gen.GetPatientParams) (*gen.PatientResponse, error) {
	dto, err := query.Execute[receptionQueries.PatientDTO](ctx, h.queryBus, receptionQueries.GetPatientV1{
		PatientID: params.PatientId,
	})
	if err != nil {
		return nil, err
	}
	return &gen.PatientResponse{
		PatientID:    dto.PatientID,
		FullName:     dto.FullName,
		Email:        dto.Email,
		Phone:        dto.Phone,
		DateOfBirth:  dto.DateOfBirth,
		Erased:       dto.Erased,
		RegisteredAt: dto.RegisteredAt,
		ErasedAt:     optNilDateTime(dto.ErasedAt),
	}, nil
}

func (h *Handler) ErasePatient(ctx context.Context, req *gen.ErasePatientRequest, params gen.ErasePatientParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.ErasePatientV1{
		PatientID: params.PatientId,
		Reason:    req.Reason,
		ErasedAt:  time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.PatientId}, nil
}
