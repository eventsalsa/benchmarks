package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	commandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
)

// CheckInPatientHandler checks an active patient into a clinic queue.
type CheckInPatientHandler struct {
	db        cqrspostgres.TxBeginner
	repo      *cqrspostgres.EventRepository[any]
	snapStore snapshot.Store
	snapCodec snapshot.Codec[domain.ClinicQueue]
	snapPol   snapshot.Policy
}

// NewCheckInPatientHandler constructs CheckInPatientHandler.
func NewCheckInPatientHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[domain.ClinicQueue],
	snapPol snapshot.Policy,
) *CheckInPatientHandler {
	return &CheckInPatientHandler{
		db:        db,
		repo:      repo,
		snapStore: snapStore,
		snapCodec: snapCodec,
		snapPol:   snapPol,
	}
}

// Handle handles v1 CheckInPatient commands (defaulting InitiatedByKiosk to false for backward compat).
func (h *CheckInPatientHandler) Handle(ctx context.Context, cmd *commandsv1.CheckInPatient) error {
	if cmd == nil {
		return domain.ErrInvalidCheckInRequest
	}
	checkedInAt := time.Now().UTC()
	if cmd.GetCheckedInAt() != nil {
		checkedInAt = cmd.GetCheckedInAt().AsTime().UTC()
	}
	return h.handleCheckIn(ctx, cmd.GetQueueId(), cmd.GetEntryId(), cmd.GetPatientId(), cmd.GetPriority(), checkedInAt, false)
}

// HandleV2 handles v2 CheckInPatient commands including caller role enforcement for kiosk priority restrictions.
func (h *CheckInPatientHandler) HandleV2(ctx context.Context, cmd *commandsv2.CheckInPatient) error {
	if cmd == nil {
		return domain.ErrInvalidCheckInRequest
	}
	checkedInAt := time.Now().UTC()
	if cmd.GetCheckedInAt() != nil {
		checkedInAt = cmd.GetCheckedInAt().AsTime().UTC()
	}
	return h.handleCheckIn(ctx, cmd.GetQueueId(), cmd.GetEntryId(), cmd.GetPatientId(), cmd.GetPriority(), checkedInAt, cmd.GetInitiatedByKiosk())
}

func (h *CheckInPatientHandler) handleCheckIn(
	ctx context.Context,
	queueID, entryID, patientID, priority string,
	checkedInAt time.Time,
	initiatedByKiosk bool,
) error {
	if _, err := uuid.Parse(patientID); err != nil {
		return domain.ErrPatientNotActive
	}
	if _, err := uuid.Parse(entryID); err != nil {
		return domain.ErrInvalidCheckInRequest
	}
	if queueID == "" {
		queueID = persistence.DefaultQueueID
	}

	return cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		var erased bool
		err := tx.QueryRow(txCtx, `
			SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE
		`, patientID).Scan(&erased)
		patientActive := false
		if err == nil {
			patientActive = !erased
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lookup patient_directory: %w", err)
		}

		snapState, snapVer, _, err := loadWithSnapshot(
			txCtx, tx, h.snapStore, h.snapCodec,
			persistence.StreamTypeClinicQueue, queueID, persistence.SnapshotSchemaVersion,
			domain.InitialClinicQueue,
		)
		if err != nil {
			return err
		}
		history, ver, err := h.repo.LoadTx(txCtx, tx, queueID)
		if err != nil {
			return err
		}
		var state domain.ClinicQueue
		if snapVer == 0 || snapVer > int64(len(history)) {
			state = foldEvents(domain.InitialClinicQueue(queueID), history, domain.EvolveClinicQueue)
			snapVer = 0
		} else {
			state = foldEvents(snapState, history[snapVer:], domain.EvolveClinicQueue)
		}

		emitted, err := domain.DecideCheckInPatient(state, domain.CheckInPatient{
			QueueID:          queueID,
			EntryID:          entryID,
			PatientID:        patientID,
			Priority:         priority,
			CheckedInAt:      checkedInAt,
			PatientActive:    patientActive,
			InitiatedByKiosk: initiatedByKiosk,
		})
		if err != nil || len(emitted) == 0 {
			return err
		}

		if err := h.repo.AppendTx(txCtx, tx, queueID, ver, emitted); err != nil {
			return err
		}
		newState := foldEvents(state, emitted, domain.EvolveClinicQueue)
		return saveSnapshotIfDue(
			txCtx, tx, h.snapStore, h.snapCodec, h.snapPol,
			persistence.StreamTypeClinicQueue, queueID, persistence.SnapshotSchemaVersion,
			ver, snapVer, int64(len(emitted)), newState,
		)
	})
}
