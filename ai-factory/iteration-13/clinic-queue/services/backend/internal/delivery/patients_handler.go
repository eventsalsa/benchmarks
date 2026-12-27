package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
)

// RegisterPatient handles POST /v1/patients.
func (h *APIHandler) RegisterPatient(ctx context.Context, req *openapi.RegisterPatientRequest) (openapi.RegisterPatientRes, error) {
	patientID := uuid.New()
	if req.PatientID.Set {
		patientID = req.PatientID.Value
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv1.RegisterPatient{
		PatientId:    patientID.String(),
		FullName:     req.FullName,
		Email:        req.Email,
		Phone:        req.Phone,
		DateOfBirth:  req.DateOfBirth,
		RegisteredAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrConflict) {
			return (*openapi.RegisterPatientConflict)(ptr(errResp("conflict", "patient registration conflict"))), nil
		}
		return (*openapi.RegisterPatientBadRequest)(ptr(errResp("invalid_request", "invalid patient details"))), nil
	}
	return &openapi.PatientCreatedResponse{PatientID: patientID}, nil
}

// GetPatient handles GET /v1/patients/{patientId}.
func (h *APIHandler) GetPatient(ctx context.Context, params openapi.GetPatientParams) (openapi.GetPatientRes, error) {
	view, err := query.Execute[*queriesv1.PatientView](ctx, h.queryBus, &queriesv1.GetPatient{
		PatientId: params.PatientId.String(),
	})
	if err != nil {
		return (*openapi.GetPatientNotFound)(ptr(errResp("not_found", "patient not found"))), nil
	}
	pid, err := uuid.Parse(view.GetPatientId())
	if err != nil {
		return (*openapi.GetPatientNotFound)(ptr(errResp("not_found", "patient not found"))), nil
	}
	resp := &openapi.PatientResponse{
		PatientID:    pid,
		FullName:     optNilString(view.FullName),
		Email:        optNilString(view.Email),
		Phone:        optNilString(view.Phone),
		DateOfBirth:  optNilString(view.DateOfBirth),
		Erased:       view.GetErased(),
		RegisteredAt: view.GetRegisteredAt().AsTime().UTC(),
		ErasedAt:     optNilDateTimeNull(),
	}
	if view.GetErasedAt() != nil {
		resp.ErasedAt = openapi.NewOptNilDateTime(view.GetErasedAt().AsTime().UTC())
	}
	return resp, nil
}

// ErasePatient handles DELETE /v1/patients/{patientId}.
func (h *APIHandler) ErasePatient(ctx context.Context, req openapi.OptErasePatientRequest, params openapi.ErasePatientParams) (openapi.ErasePatientRes, error) {
	reason := "gdpr_erasure"
	if req.Set && req.Value.Reason.Set {
		reason = req.Value.Reason.Value
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv1.ErasePatient{
		PatientId: params.PatientId.String(),
		Reason:    reason,
		ErasedAt:  timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		return (*openapi.ErasePatientNotFound)(ptr(errResp("not_found", "patient not found"))), nil
	}
	return &openapi.ErasePatientNoContent{}, nil
}

func ptr[T any](v T) *T { return &v }
