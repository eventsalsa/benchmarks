package cqrs

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

// CommandHandlers adapts reception protobuf commands onto aggregate deciders.
type CommandHandlers struct {
	patients       *persistence.AggregateStore[domain.Patient, v1.Event]
	queueEntries   *persistence.AggregateStore[domain.QueueEntry, v1.Event]
	keyStore       *encryptionpostgres.Store
	cachingKeyring *kek.CachingKeyring
}

func NewCommandHandlers(
	patients *persistence.AggregateStore[domain.Patient, v1.Event],
	queueEntries *persistence.AggregateStore[domain.QueueEntry, v1.Event],
	keyStore *encryptionpostgres.Store,
	cachingKeyring *kek.CachingKeyring,
) *CommandHandlers {
	return &CommandHandlers{
		patients:       patients,
		queueEntries:   queueEntries,
		keyStore:       keyStore,
		cachingKeyring: cachingKeyring,
	}
}

func RegisterCommandHandlers(bus *command.Bus, handlers *CommandHandlers) error {
	if err := command.Register[*public.RegisterPatient](bus, command.Func[*public.RegisterPatient](handlers.handleRegisterPatient)); err != nil {
		return err
	}
	if err := command.Register[*public.UpdatePatientContact](bus, command.Func[*public.UpdatePatientContact](handlers.handleUpdatePatientContact)); err != nil {
		return err
	}
	if err := command.Register[*public.ErasePatient](bus, command.Func[*public.ErasePatient](handlers.handleErasePatient)); err != nil {
		return err
	}
	if err := command.Register[*public.CheckInPatient](bus, command.Func[*public.CheckInPatient](handlers.handleCheckInPatient)); err != nil {
		return err
	}
	if err := command.Register[*public.CallNextPatient](bus, command.Func[*public.CallNextPatient](handlers.handleCallNextPatient)); err != nil {
		return err
	}
	if err := command.Register[*public.CancelQueueEntry](bus, command.Func[*public.CancelQueueEntry](handlers.handleCancelQueueEntry)); err != nil {
		return err
	}
	return command.Register[*public.MarkNoShow](bus, command.Func[*public.MarkNoShow](handlers.handleMarkNoShow))
}

func (h *CommandHandlers) handleRegisterPatient(ctx context.Context, cmd *public.RegisterPatient) error {
	patientID := strings.TrimSpace(cmd.GetPatientId())
	err := h.patients.Write(ctx, patientID, func(state domain.Patient) ([]v1.Event, error) {
		return domain.DecideRegisterPatient(state, domain.RegisterPatient{
			PatientID:    cmd.GetPatientId(),
			FullName:     cmd.GetFullName(),
			ContactPhone: cmd.GetContactPhone(),
			RegisteredAt: public.TimestampToString(cmd.GetRegisteredAt()),
		})
	}, persistence.WriteHooks[domain.Patient, v1.Event]{
		BeforeAppend: func(txCtx context.Context, tx pgx.Tx, id string, events []v1.Event) error {
			for _, event := range events {
				if _, ok := event.(v1.PatientRegistered); !ok {
					continue
				}
				if _, createErr := h.keyStore.CreateKey(txCtx, tx, "patient", id); createErr != nil {
					return createErr
				}
			}
			return nil
		},
	})
	return translateError(err)
}

func (h *CommandHandlers) handleUpdatePatientContact(ctx context.Context, cmd *public.UpdatePatientContact) error {
	patientID := strings.TrimSpace(cmd.GetPatientId())
	err := h.patients.Write(ctx, patientID, func(state domain.Patient) ([]v1.Event, error) {
		return domain.DecideUpdatePatientContact(state, domain.UpdatePatientContact{
			PatientID:    cmd.GetPatientId(),
			ContactPhone: cmd.GetContactPhone(),
			UpdatedAt:    public.TimestampToString(cmd.GetUpdatedAt()),
		})
	}, persistence.WriteHooks[domain.Patient, v1.Event]{
		BeforeDecide: func(txCtx context.Context, tx pgx.Tx, _ string, state domain.Patient) error {
			if !state.Registered {
				return nil
			}
			return checkActivePatientKey(txCtx, tx, h.keyStore, state.PatientID)
		},
	})
	return translateError(err)
}

func (h *CommandHandlers) handleErasePatient(ctx context.Context, cmd *public.ErasePatient) error {
	patientID := strings.TrimSpace(cmd.GetPatientId())
	err := h.patients.Write(ctx, patientID, func(state domain.Patient) ([]v1.Event, error) {
		return domain.DecideErasePatient(state, domain.ErasePatient{
			PatientID: cmd.GetPatientId(),
			ErasedAt:  public.TimestampToString(cmd.GetErasedAt()),
		})
	}, persistence.WriteHooks[domain.Patient, v1.Event]{
		SkipSnapshot: func(events []v1.Event) bool {
			for _, event := range events {
				if _, ok := event.(v1.PatientErased); ok {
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

func (h *CommandHandlers) handleCheckInPatient(ctx context.Context, cmd *public.CheckInPatient) error {
	entryID := strings.TrimSpace(cmd.GetEntryId())
	patientID := strings.TrimSpace(cmd.GetPatientId())
	err := h.queueEntries.Write(ctx, entryID, func(state domain.QueueEntry) ([]v1.Event, error) {
		return domain.DecideCheckInPatient(state, domain.CheckInPatient{
			EntryID:     cmd.GetEntryId(),
			PatientID:   cmd.GetPatientId(),
			Priority:    cmd.GetPriority(),
			VisitReason: cmd.GetVisitReason(),
			CheckedInAt: public.TimestampToString(cmd.GetCheckedInAt()),
		})
	}, persistence.WriteHooks[domain.QueueEntry, v1.Event]{
		BeforeDecide: func(txCtx context.Context, tx pgx.Tx, _ string, _ domain.QueueEntry) error {
			if patientID == "" {
				return nil
			}
			return checkActivePatientKey(txCtx, tx, h.keyStore, patientID)
		},
	})
	return translateError(err)
}

func (h *CommandHandlers) handleCallNextPatient(ctx context.Context, cmd *public.CallNextPatient) error {
	entryID := strings.TrimSpace(cmd.GetEntryId())
	err := h.queueEntries.Write(ctx, entryID, func(state domain.QueueEntry) ([]v1.Event, error) {
		return domain.DecideCallNextPatient(state, domain.CallNextPatient{
			EntryID:  cmd.GetEntryId(),
			Room:     cmd.GetRoom(),
			CalledAt: public.TimestampToString(cmd.GetCalledAt()),
		})
	}, persistence.WriteHooks[domain.QueueEntry, v1.Event]{})
	return translateError(err)
}

func (h *CommandHandlers) handleCancelQueueEntry(ctx context.Context, cmd *public.CancelQueueEntry) error {
	entryID := strings.TrimSpace(cmd.GetEntryId())
	err := h.queueEntries.Write(ctx, entryID, func(state domain.QueueEntry) ([]v1.Event, error) {
		return domain.DecideCancelQueueEntry(state, domain.CancelQueueEntry{
			EntryID:     cmd.GetEntryId(),
			ReasonCode:  cmd.GetReasonCode(),
			CancelledAt: public.TimestampToString(cmd.GetCancelledAt()),
		})
	}, persistence.WriteHooks[domain.QueueEntry, v1.Event]{})
	return translateError(err)
}

func (h *CommandHandlers) handleMarkNoShow(ctx context.Context, cmd *public.MarkNoShow) error {
	entryID := strings.TrimSpace(cmd.GetEntryId())
	err := h.queueEntries.Write(ctx, entryID, func(state domain.QueueEntry) ([]v1.Event, error) {
		return domain.DecideMarkNoShow(state, domain.MarkNoShow{
			EntryID:  cmd.GetEntryId(),
			MarkedAt: public.TimestampToString(cmd.GetMarkedAt()),
		})
	}, persistence.WriteHooks[domain.QueueEntry, v1.Event]{})
	return translateError(err)
}
