package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// RegisterPatient registers a new patient.
func (h *Handler) RegisterPatient(ctx context.Context, req *oas.RegisterPatientRequest) (oas.RegisterPatientRes, error) {
	patientID := uuid.New()
	var email *string
	if req.ContactEmail.Set && !req.ContactEmail.Null {
		v := req.ContactEmail.Value
		email = &v
	}
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.RegisterPatient{
		PatientId:    patientID.String(),
		FullName:     req.FullName,
		DateOfBirth:  req.DateOfBirth,
		ContactPhone: req.ContactPhone,
		ContactEmail: email,
		RegisteredAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrInvalidInput):
			return (*oas.RegisterPatientUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		case errors.Is(err, recpublic.ErrConflict):
			return (*oas.RegisterPatientConflict)(ptrErr("conflict", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.PatientIDResponse{PatientID: patientID}, nil
}

// GetPatientSummary returns a single patient summary (decrypted if active, redacted if erased).
func (h *Handler) GetPatientSummary(ctx context.Context, params oas.GetPatientSummaryParams) (oas.GetPatientSummaryRes, error) {
	res, err := query.Execute[*receptionqueriesv1.PatientSummary](ctx, h.queryBus, &receptionqueriesv1.GetPatientSummary{
		PatientId: params.PatientID.String(),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrNotFound) {
			return (*oas.GetPatientSummaryNotFound)(ptrErr("not_found", "resource not found")), nil
		}
		return nil, err
	}
	return toOASPatientSummary(res), nil
}

// ListPatientSummaries returns bounded patient summaries.
func (h *Handler) ListPatientSummaries(ctx context.Context, params oas.ListPatientSummariesParams) (oas.ListPatientSummariesRes, error) {
	limit := int32(pagination.DefaultPageSize)
	if params.Limit.Set {
		limit = safeInt32(params.Limit.Value)
	}
	offset := int32(0)
	if params.Offset.Set {
		offset = safeInt32(params.Offset.Value)
	}
	var erased *bool
	if params.Erased.Set {
		v := params.Erased.Value
		erased = &v
	}
	res, err := query.Execute[*receptionqueriesv1.PatientSummaryList](ctx, h.queryBus, &receptionqueriesv1.ListPatientSummaries{
		Erased: erased,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrInvalidInput) {
			return (*oas.ListPatientSummariesBadRequest)(ptrErr("bad_request", "invalid query")), nil
		}
		return nil, err
	}
	items := make([]oas.PatientSummaryResponse, 0, len(res.GetItems()))
	for _, item := range res.GetItems() {
		items = append(items, *toOASPatientSummary(item))
	}
	return &oas.PatientSummaryListResponse{Items: items, Total: res.GetTotal()}, nil
}

// ErasePatientData executes GDPR erasure for a patient (idempotent).
func (h *Handler) ErasePatientData(ctx context.Context, params oas.ErasePatientDataParams) (oas.ErasePatientDataRes, error) {
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.ErasePatientData{
		PatientId: params.PatientID.String(),
		ErasedAt:  timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrNotFound) {
			return (*oas.ErasePatientDataNotFound)(ptrErr("not_found", "resource not found")), nil
		}
		return nil, err
	}
	return &oas.PatientIDResponse{PatientID: params.PatientID}, nil
}

func toOASPatientSummary(pb *receptionqueriesv1.PatientSummary) *oas.PatientSummaryResponse {
	id, _ := uuid.Parse(pb.GetPatientId())
	out := &oas.PatientSummaryResponse{
		PatientID:    id,
		Erased:       pb.GetErased(),
		RegisteredAt: pb.GetRegisteredAt().AsTime().UTC(),
	}
	if pb.FullName != nil {
		out.FullName = oas.NewOptNilString(pb.GetFullName())
	} else {
		out.FullName = oas.OptNilString{Null: true}
	}
	if pb.DateOfBirth != nil {
		out.DateOfBirth = oas.NewOptNilString(pb.GetDateOfBirth())
	} else {
		out.DateOfBirth = oas.OptNilString{Null: true}
	}
	if pb.ContactPhone != nil {
		out.ContactPhone = oas.NewOptNilString(pb.GetContactPhone())
	} else {
		out.ContactPhone = oas.OptNilString{Null: true}
	}
	if pb.ContactEmail != nil {
		out.ContactEmail = oas.NewOptNilString(pb.GetContactEmail())
	} else {
		out.ContactEmail = oas.OptNilString{Null: true}
	}
	if pb.GetErasedAt() != nil && pb.GetErasedAt().IsValid() {
		out.ErasedAt = oas.NewOptNilDateTime(pb.GetErasedAt().AsTime().UTC())
	} else {
		out.ErasedAt = oas.OptNilDateTime{Null: true}
	}
	return out
}

func ptrErr(code, msg string) *oas.ErrorResponse {
	e := opaqueErr(code, msg)
	return &e
}
