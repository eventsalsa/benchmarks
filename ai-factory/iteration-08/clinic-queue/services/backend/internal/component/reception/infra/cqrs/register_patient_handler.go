package cqrs

import (
	"context"
	"errors"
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

// RegisterPatientHandler creates the patient erasable DEK and appends PatientRegistered atomically.
type RegisterPatientHandler struct {
	DB        eventsalsaenc.TxBeginner
	Patients  *eventsalsaenc.EventRepository[v1.Event]
	Snapshots *snapshot.Repository[domain.PatientState]
	Keys      *persistence.Keys
}

// Handle executes RegisterPatient in one explicit transaction.
func (h *RegisterPatientHandler) Handle(ctx context.Context, cmd pubcommands.RegisterPatient) error {
	domainCmd := domain.RegisterPatient{
		PatientID:    cmd.PatientID,
		FullName:     cmd.FullName,
		ContactInfo:  cmd.ContactInfo,
		RegisteredAt: cmd.RegisteredAt,
	}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.Patients.LoadTx(ctx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		state := foldPatientEvents(cmd.PatientID, events)
		emitted, err := domain.DecideRegisterPatient(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, cmd.PatientID)
		if err != nil {
			return err
		}
		if destroyed {
			return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
		}
		if _, err := h.Keys.Store.CreateKey(ctx, tx, persistence.PatientKeyScope, cmd.PatientID); err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return fmt.Errorf("%w: %w", public.ErrPatientErased, err)
			}
			return err
		}
		if err := h.Patients.AppendTx(ctx, tx, cmd.PatientID, version, emitted); err != nil {
			return err
		}
		nextState := advancePatient(state, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.PatientID, version+int64(len(emitted)), nextState)
	})
}
