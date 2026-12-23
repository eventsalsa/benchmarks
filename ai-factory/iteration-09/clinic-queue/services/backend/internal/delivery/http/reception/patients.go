package reception

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
)

func (h *Handler) RegisterPatient(ctx context.Context, req *ogen.RegisterPatientRequest) (ogen.RegisterPatientRes, error) {
	patientID := req.PatientId.Or("")
	if patientID == "" {
		patientID = uuid.NewString()
	}
	err := h.commands.Dispatch(ctx, publiccommands.RegisterPatient{
		PatientID:    patientID,
		FullName:     req.FullName,
		DateOfBirth:  req.DateOfBirth,
		Email:        req.Email,
		Phone:        req.Phone,
		RegisteredAt: h.now(),
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	view, err := queryPatient(ctx, h, patientID)
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return patientResponse(view), nil
}

func (h *Handler) GetPatient(ctx context.Context, params ogen.GetPatientParams) (ogen.GetPatientRes, error) {
	view, err := queryPatient(ctx, h, params.PatientId)
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return patientResponse(view), nil
}

func (h *Handler) ErasePatient(ctx context.Context, params ogen.ErasePatientParams) (ogen.ErasePatientRes, error) {
	err := h.commands.Dispatch(ctx, publiccommands.ErasePatient{PatientID: params.PatientId, ErasedAt: h.now()})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.ErasePatientNoContent{}, nil
}

func queryPatient(ctx context.Context, h *Handler, patientID string) (publicqueries.PatientView, error) {
	return query.Execute[publicqueries.PatientView](ctx, h.queries, publicqueries.GetPatient{PatientID: patientID})
}

func patientResponse(view publicqueries.PatientView) *ogen.PatientResponse {
	resp := &ogen.PatientResponse{
		PatientId:    view.PatientID,
		Status:       view.Status,
		FullName:     view.FullName,
		DateOfBirth:  view.DateOfBirth,
		Email:        view.Email,
		Phone:        view.Phone,
		RegisteredAt: view.RegisteredAt,
	}
	if view.ErasedAt != nil {
		resp.ErasedAt = ogen.NewOptNilDateTime(*view.ErasedAt)
	}
	return resp
}
