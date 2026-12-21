package cqrs

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"clinicqueue/internal/component/consultation/domain"
	"clinicqueue/internal/component/consultation/infra/persistence"
	"clinicqueue/internal/component/consultation/public"
	"clinicqueue/internal/component/consultation/public/commands"
)

// RecordClinicalNotesHandler handles public RecordClinicalNotes commands.
type RecordClinicalNotesHandler struct {
	repo *persistence.ConsultationRepository
}

// NewRecordClinicalNotesHandler constructs the RecordClinicalNotes command handler.
func NewRecordClinicalNotesHandler(
	repo *persistence.ConsultationRepository,
) *RecordClinicalNotesHandler {
	if repo == nil {
		panic("consultation cqrs: repository is required")
	}
	return &RecordClinicalNotesHandler{repo: repo}
}

// Handle records encrypted clinical notes for an already opened consultation.
func (h *RecordClinicalNotesHandler) Handle(ctx context.Context, cmd *commands.RecordClinicalNotes) error {
	consultationID, ok := canonicalUUID(cmd.GetConsultationId())
	if !ok {
		return public.ErrConsultationNotFound
	}
	_, err := h.repo.Execute(ctx, consultationID, func(state domain.Consultation) ([]any, error) {
		return domain.DecideRecordClinicalNotes(state, domain.RecordClinicalNotes{
			ConsultationID: consultationID,
			Notes:          cmd.GetNotes(),
			RecordedAt:     timeOrNow(cmd.GetRecordedAt()),
		})
	}, persistence.ConsultationHooks{})
	return MapError(err)
}

func timeOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		if t := ts.AsTime(); !t.IsZero() {
			return t
		}
	}
	return time.Now().UTC()
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
