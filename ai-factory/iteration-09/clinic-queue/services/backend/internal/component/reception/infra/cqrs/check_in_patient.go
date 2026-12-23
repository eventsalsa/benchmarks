package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

type CheckInPatientHandler struct {
	bundle *recpersistence.Bundle
}

func NewCheckInPatientHandler(bundle *recpersistence.Bundle) *CheckInPatientHandler {
	return &CheckInPatientHandler{bundle: bundle}
}

func (h *CheckInPatientHandler) Handle(ctx context.Context, cmd publiccommands.CheckInPatient) error {
	checkIn := domain.CheckInPatient{
		QueueEntryID: cmd.QueueEntryID,
		PatientID:    cmd.PatientID,
		LocationID:   cmd.LocationID,
		TicketNumber: cmd.TicketNumber,
		CheckedInAt:  cmd.CheckedInAt,
	}
	if err := domain.ValidateCheckIn(checkIn); err != nil {
		return err
	}
	queueEntryID := strings.TrimSpace(cmd.QueueEntryID)
	return cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var patientStatus string
		err := tx.QueryRow(ctx, `
			SELECT status FROM reception.patient_directory
			WHERE patient_id = $1 FOR UPDATE`, strings.TrimSpace(cmd.PatientID)).Scan(&patientStatus)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && patientStatus != "active") {
			return domain.ErrPatientUnavailable
		}
		if err != nil {
			return err
		}
		events, version, err := h.bundle.QueueEntries.LoadTx(ctx, tx, queueEntryID)
		if err != nil {
			return err
		}
		state := domain.FoldQueueEntryState(queueEntryID, events)
		domainEvents, err := domain.DecideCheckIn(state, checkIn)
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		if err := h.bundle.QueueEntries.AppendTx(ctx, tx, queueEntryID, version, domainEvents); err != nil {
			if recpersistence.IsUniqueViolation(err) {
				return domain.ErrDuplicateActiveTicket
			}
			return err
		}
		return nil
	})
}
