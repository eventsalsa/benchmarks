package consultation

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
)

func (h *Handler) GetConsultationPatient(ctx context.Context, params ogen.GetConsultationPatientParams) (ogen.GetConsultationPatientRes, error) {
	view, err := query.Execute[publicqueries.ConsultationPatientView](ctx, h.queries, publicqueries.GetConsultationPatient{PatientID: params.PatientId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	resp := &ogen.ConsultationPatientResponse{
		PatientId:   view.PatientID,
		Status:      view.Status,
		FullName:    view.FullName,
		DateOfBirth: view.DateOfBirth,
		Email:       view.Email,
		Phone:       view.Phone,
	}
	if !view.SyncedAt.IsZero() {
		resp.SyncedAt = ogen.NewOptDateTime(view.SyncedAt)
	}
	if view.ErasedAt != nil {
		resp.ErasedAt = ogen.NewOptNilDateTime(*view.ErasedAt)
	}
	return resp, nil
}
