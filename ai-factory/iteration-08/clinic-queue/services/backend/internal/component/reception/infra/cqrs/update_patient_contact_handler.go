package cqrs

import (
	"context"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
	"clinic-queue/backend/internal/component/reception/infra/persistence"
	"clinic-queue/backend/internal/component/reception/public"
	pubcommands "clinic-queue/backend/internal/component/reception/public/commands"
)

// UpdatePatientContactHandler updates the patient contact using the existing active DEK only.
type UpdatePatientContactHandler struct {
	DB        eventsalsaenc.TxBeginner
	Patients  *eventsalsaenc.EventRepository[v1.Event]
	Snapshots *snapshot.Repository[domain.PatientState]
	Keys      *persistence.Keys
}

// Handle executes UpdatePatientContact in one explicit transaction.
func (h *UpdatePatientContactHandler) Handle(ctx context.Context, cmd pubcommands.UpdatePatientContact) error {
	domainCmd := domain.UpdatePatientContact{
		PatientID:   cmd.PatientID,
		ContactInfo: cmd.ContactInfo,
		UpdatedAt:   cmd.UpdatedAt,
	}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, cmd.PatientID)
		if err != nil {
			return err
		}
		if destroyed {
			return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
		}
		events, version, err := h.Patients.LoadTx(ctx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		state := foldPatientEvents(cmd.PatientID, events)
		emitted, err := domain.DecideUpdatePatientContact(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if err := h.Patients.AppendTx(ctx, tx, cmd.PatientID, version, emitted); err != nil {
			return err
		}
		nextState := advancePatient(state, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.PatientID, version+int64(len(emitted)), nextState)
	})
}
