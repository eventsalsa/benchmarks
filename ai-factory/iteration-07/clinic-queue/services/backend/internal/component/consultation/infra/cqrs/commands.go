package cqrs

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

// CommandHandlers adapts consultation protobuf commands onto the consultation and follow-up aggregates.
type CommandHandlers struct {
	consultations  *persistence.AggregateStore[domain.Consultation, v1.Event]
	followUps      *persistence.AggregateStore[domain.FollowUp, v1.Event]
	keyStore       *encryptionpostgres.Store
	cachingKeyring *kek.CachingKeyring
}

func NewCommandHandlers(
	consultations *persistence.AggregateStore[domain.Consultation, v1.Event],
	followUps *persistence.AggregateStore[domain.FollowUp, v1.Event],
	keyStore *encryptionpostgres.Store,
	cachingKeyring *kek.CachingKeyring,
) *CommandHandlers {
	return &CommandHandlers{
		consultations:  consultations,
		followUps:      followUps,
		keyStore:       keyStore,
		cachingKeyring: cachingKeyring,
	}
}

func RegisterCommandHandlers(bus *command.Bus, handlers *CommandHandlers) error {
	if err := command.Register[*public.OpenConsultation](bus, command.Func[*public.OpenConsultation](handlers.handleOpenConsultation)); err != nil {
		return err
	}
	if err := command.Register[*public.StartConsultation](bus, command.Func[*public.StartConsultation](handlers.handleStartConsultation)); err != nil {
		return err
	}
	if err := command.Register[*public.RecordClinicalNote](bus, command.Func[*public.RecordClinicalNote](handlers.handleRecordClinicalNote)); err != nil {
		return err
	}
	if err := command.Register[*public.CompleteConsultation](bus, command.Func[*public.CompleteConsultation](handlers.handleCompleteConsultation)); err != nil {
		return err
	}
	if err := command.Register[*public.RedactPatientConsultation](bus, command.Func[*public.RedactPatientConsultation](handlers.handleRedactPatientConsultation)); err != nil {
		return err
	}
	if err := command.Register[*public.ScheduleFollowUp](bus, command.Func[*public.ScheduleFollowUp](handlers.handleScheduleFollowUp)); err != nil {
		return err
	}
	return command.Register[*public.CancelFollowUp](bus, command.Func[*public.CancelFollowUp](handlers.handleCancelFollowUp))
}

func (h *CommandHandlers) handleOpenConsultation(ctx context.Context, cmd *public.OpenConsultation) error {
	consultationID := strings.TrimSpace(cmd.GetConsultationId())
	err := h.consultations.Write(ctx, consultationID, func(state domain.Consultation) ([]v1.Event, error) {
		return domain.DecideOpenConsultation(state, domain.OpenConsultation{
			ConsultationID: cmd.GetConsultationId(),
			EntryID:        cmd.GetEntryId(),
			PatientID:      cmd.GetPatientId(),
			Room:           cmd.GetRoom(),
			OpenedAt:       public.TimestampToString(cmd.GetOpenedAt()),
		})
	}, persistence.WriteHooks[domain.Consultation, v1.Event]{
		BeforeAppend: func(txCtx context.Context, tx pgx.Tx, id string, events []v1.Event) error {
			for _, event := range events {
				if _, ok := event.(v1.ConsultationOpened); !ok {
					continue
				}
				if _, createErr := h.keyStore.CreateKey(txCtx, tx, "consultation", id); createErr != nil {
					return createErr
				}
			}
			return nil
		},
	})
	return translateError(err)
}

func (h *CommandHandlers) handleStartConsultation(ctx context.Context, cmd *public.StartConsultation) error {
	consultationID := strings.TrimSpace(cmd.GetConsultationId())
	err := h.consultations.Write(ctx, consultationID, func(state domain.Consultation) ([]v1.Event, error) {
		return domain.DecideStartConsultation(state, domain.StartConsultation{
			ConsultationID: cmd.GetConsultationId(),
			ClinicianID:    cmd.GetClinicianId(),
			BillingRef:     cmd.GetBillingRef(),
			StartedAt:      public.TimestampToString(cmd.GetStartedAt()),
		})
	}, persistence.WriteHooks[domain.Consultation, v1.Event]{})
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return errors.Join(public.ErrConsultationNotFound, err)
	}
	return translateError(err)
}

func (h *CommandHandlers) handleRecordClinicalNote(ctx context.Context, cmd *public.RecordClinicalNote) error {
	consultationID := strings.TrimSpace(cmd.GetConsultationId())
	err := h.consultations.Write(ctx, consultationID, func(state domain.Consultation) ([]v1.Event, error) {
		return domain.DecideRecordClinicalNote(state, domain.RecordClinicalNote{
			ConsultationID: cmd.GetConsultationId(),
			NoteID:         cmd.GetNoteId(),
			NoteText:       cmd.GetNoteText(),
			RecordedAt:     public.TimestampToString(cmd.GetRecordedAt()),
		})
	}, persistence.WriteHooks[domain.Consultation, v1.Event]{
		BeforeDecide: func(txCtx context.Context, tx pgx.Tx, _ string, state domain.Consultation) error {
			if !state.Opened || state.PatientID == "" {
				return nil
			}
			return checkActivePatientKey(txCtx, tx, h.keyStore, state.PatientID)
		},
	})
	return translateError(err)
}

func (h *CommandHandlers) handleCompleteConsultation(ctx context.Context, cmd *public.CompleteConsultation) error {
	consultationID := strings.TrimSpace(cmd.GetConsultationId())
	err := h.consultations.Write(ctx, consultationID, func(state domain.Consultation) ([]v1.Event, error) {
		return domain.DecideCompleteConsultation(state, domain.CompleteConsultation{
			ConsultationID: cmd.GetConsultationId(),
			Outcome:        cmd.GetOutcome(),
			CompletedAt:    public.TimestampToString(cmd.GetCompletedAt()),
		})
	}, persistence.WriteHooks[domain.Consultation, v1.Event]{})
	return translateError(err)
}

func (h *CommandHandlers) handleRedactPatientConsultation(ctx context.Context, cmd *public.RedactPatientConsultation) error {
	consultationID := strings.TrimSpace(cmd.GetConsultationId())
	err := h.consultations.Write(ctx, consultationID, func(state domain.Consultation) ([]v1.Event, error) {
		return domain.DecideRedactPatientConsultation(state, domain.RedactPatientConsultation{
			ConsultationID: cmd.GetConsultationId(),
			PatientID:      cmd.GetPatientId(),
			ErasedAt:       public.TimestampToString(cmd.GetErasedAt()),
		})
	}, persistence.WriteHooks[domain.Consultation, v1.Event]{
		SkipSnapshot: func(events []v1.Event) bool {
			for _, event := range events {
				if _, ok := event.(v1.ConsultationPatientErased); ok {
					return true
				}
			}
			return false
		},
		AfterCommit: func() {
			h.cachingKeyring.Invalidate()
		},
	})
	return translateError(err)
}
