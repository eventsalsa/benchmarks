package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	consultqv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	qv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

// ErasePatientData executes GDPR erasure for a patient across both bounded contexts (DataProtectionOfficer).
func (s *Server) ErasePatientData(ctx context.Context, req *gen.ErasePatientRequest, params gen.ErasePatientDataParams) (gen.ErasePatientDataRes, error) {
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.ErasePatientData{
		PatientId: params.PatientID,
		Reason:    req.Reason,
		ErasedAt:  timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.PatientView](ctx, s.receptionQuery, &qv1.GetPatient{PatientId: params.PatientID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapPatient(view)
	return &resp, nil
}

// DpoGetPatient inspects patient erasure status (DataProtectionOfficer).
func (s *Server) DpoGetPatient(ctx context.Context, params gen.DpoGetPatientParams) (gen.DpoGetPatientRes, error) {
	view, err := query.Execute[*qv1.PatientView](ctx, s.receptionQuery, &qv1.GetPatient{PatientId: params.PatientID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapPatient(view)
	return &resp, nil
}

// DpoListPatientConsultations verifies consultation history integrity post-erasure (DataProtectionOfficer).
func (s *Server) DpoListPatientConsultations(ctx context.Context, params gen.DpoListPatientConsultationsParams) (gen.DpoListPatientConsultationsRes, error) {
	list, err := query.Execute[*consultqv1.ConsultationListView](ctx, s.consultQuery, &consultqv1.ListConsultations{
		PatientId: params.PatientID,
	})
	if err != nil {
		return mapDomainError(err), nil
	}
	out := make([]gen.ConsultationResponse, 0, len(list.GetConsultations()))
	for _, c := range list.GetConsultations() {
		out = append(out, mapConsultation(c))
	}
	return &gen.ConsultationListResponse{Consultations: out}, nil
}
