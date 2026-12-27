package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
)

// RecordConsultationNotesHandler records encrypted clinical notes while serializing against patient erasure.
type RecordConsultationNotesHandler struct {
	db        cqrspostgres.TxBeginner
	repo      *cqrspostgres.EventRepository[any]
	keyStore  *encpostgres.Store
	snapStore snapshot.Store
	snapCodec snapshot.Codec[domain.Consultation]
	snapPol   snapshot.Policy
}

// NewRecordConsultationNotesHandler constructs RecordConsultationNotesHandler.
func NewRecordConsultationNotesHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	keyStore *encpostgres.Store,
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[domain.Consultation],
	snapPol snapshot.Policy,
) *RecordConsultationNotesHandler {
	return &RecordConsultationNotesHandler{
		db:        db,
		repo:      repo,
		keyStore:  keyStore,
		snapStore: snapStore,
		snapCodec: snapCodec,
		snapPol:   snapPol,
	}
}

// Handle locks patient_profiles FOR UPDATE to serialize against concurrent ErasePatientData.
func (h *RecordConsultationNotesHandler) Handle(ctx context.Context, cmd *commandsv1.RecordConsultationNotes) error {
	if cmd == nil {
		return domain.ErrConsultationNotFound
	}
	if _, err := uuid.Parse(cmd.GetConsultationId()); err != nil {
		return domain.ErrConsultationNotFound
	}
	recordedAt := time.Now().UTC()
	if cmd.GetRecordedAt() != nil {
		recordedAt = cmd.GetRecordedAt().AsTime().UTC()
	}

	return cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		snapState, snapVer, err := loadWithSnapshot(
			txCtx, tx, h.snapStore, h.snapCodec,
			persistence.StreamTypeConsultation, cmd.GetConsultationId(), persistence.SnapshotSchemaVersion,
			domain.InitialConsultation,
		)
		if err != nil {
			return err
		}
		history, ver, err := h.repo.LoadTx(txCtx, tx, cmd.GetConsultationId())
		if err != nil {
			return err
		}
		state := snapState
		if snapVer == 0 || snapVer > int64(len(history)) {
			state = foldEvents(domain.InitialConsultation(cmd.GetConsultationId()), history, domain.EvolveConsultation)
			snapVer = 0
		} else {
			state = foldEvents(snapState, history[snapVer:], domain.EvolveConsultation)
		}

		patientErased := false
		if state.Exists && state.PatientID != "" {
			// Serialize against ErasePatientData on the patient_profiles lock row.
			var erased bool
			lockErr := tx.QueryRow(txCtx, `
				SELECT erased FROM consultations.patient_profiles WHERE patient_id = $1 FOR UPDATE
			`, state.PatientID).Scan(&erased)
			if lockErr == nil {
				patientErased = erased
			} else if !errors.Is(lockErr, pgx.ErrNoRows) {
				return fmt.Errorf("lock patient_profiles: %w", lockErr)
			}
			if !patientErased {
				destroyed, dErr := h.keyStore.IsDestroyed(txCtx, tx, concrypto.ScopePatientData, state.PatientID)
				if dErr != nil {
					return fmt.Errorf("check key tombstone: %w", dErr)
				}
				patientErased = destroyed
			}
		}

		emitted, err := domain.DecideRecordConsultationNotes(state, domain.RecordConsultationNotes{
			ConsultationID: cmd.GetConsultationId(),
			ClinicalNotes:  cmd.GetClinicalNotes(),
			OutcomeCode:    cmd.OutcomeCode,
			OutcomeSummary: cmd.OutcomeSummary,
			RecordedAt:     recordedAt,
			PatientErased:  patientErased,
		})
		if err != nil || len(emitted) == 0 {
			return err
		}

		if err := h.repo.AppendTx(txCtx, tx, cmd.GetConsultationId(), ver, emitted); err != nil {
			return err
		}
		newState := foldEvents(state, emitted, domain.EvolveConsultation)
		return saveSnapshotIfDue(
			txCtx, tx, h.snapStore, h.snapCodec, h.snapPol,
			persistence.StreamTypeConsultation, cmd.GetConsultationId(), persistence.SnapshotSchemaVersion,
			ver, snapVer, int64(len(emitted)), newState,
		)
	})
}
