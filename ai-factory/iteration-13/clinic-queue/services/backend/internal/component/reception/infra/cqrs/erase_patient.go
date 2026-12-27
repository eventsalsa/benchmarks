package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	"eventsalsa.dev/encryption/kek"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// ErasePatientHandler executes atomic GDPR erasure for a patient inside reception.
type ErasePatientHandler struct {
	db          cqrspostgres.TxBeginner
	repo        *cqrspostgres.EventRepository[any]
	keyStore    *encpostgres.Store
	snapStore   snapshot.Store
	dlqStore    *dlqpostgres.DLQ
	cachingRing *kek.CachingKeyring
}

// NewErasePatientHandler constructs ErasePatientHandler.
func NewErasePatientHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	keyStore *encpostgres.Store,
	snapStore snapshot.Store,
	dlqStore *dlqpostgres.DLQ,
	cachingRing *kek.CachingKeyring,
) *ErasePatientHandler {
	return &ErasePatientHandler{
		db:          db,
		repo:        repo,
		keyStore:    keyStore,
		snapStore:   snapStore,
		dlqStore:    dlqStore,
		cachingRing: cachingRing,
	}
}

// Handle erases PII atomically: appends PatientErased, scrubs patient_directory,
// destroys DEKs (tombstone), deletes snapshots, scrubs DLQ, and invalidates KEK cache post-commit.
func (h *ErasePatientHandler) Handle(ctx context.Context, cmd *commandsv1.ErasePatient) error {
	if cmd == nil {
		return domain.ErrPatientNotFound
	}
	if _, err := uuid.Parse(cmd.GetPatientId()); err != nil {
		return domain.ErrPatientNotFound
	}
	erasedAt := time.Now().UTC()
	if cmd.GetErasedAt() != nil {
		erasedAt = cmd.GetErasedAt().AsTime().UTC()
	}

	var didErase bool
	err := cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		// Serialize concurrent CheckInPatient / IssueKioskCredential against erasure.
		var locked bool
		lockErr := tx.QueryRow(txCtx, `
			SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE
		`, cmd.GetPatientId()).Scan(&locked)
		if lockErr != nil && !errors.Is(lockErr, pgx.ErrNoRows) {
			return fmt.Errorf("lock patient_directory: %w", lockErr)
		}

		history, ver, err := h.repo.LoadTx(txCtx, tx, cmd.GetPatientId())
		if err != nil {
			return err
		}
		state := foldEvents(domain.InitialPatient(cmd.GetPatientId()), history, domain.EvolvePatient)

		emitted, err := domain.DecideErasePatient(state, domain.ErasePatient{
			PatientID: cmd.GetPatientId(),
			Reason:    cmd.GetReason(),
			ErasedAt:  erasedAt,
		})
		if err != nil || len(emitted) == 0 {
			return err
		}

		if err := h.repo.AppendTx(txCtx, tx, cmd.GetPatientId(), ver, emitted); err != nil {
			return err
		}
		if err := h.keyStore.DestroyKeys(txCtx, tx, reccrypto.ScopePatientPII, cmd.GetPatientId()); err != nil {
			return fmt.Errorf("destroy patient DEK: %w", err)
		}
		if err := h.snapStore.Delete(txCtx, tx, persistence.StreamTypePatient, cmd.GetPatientId()); err != nil {
			return fmt.Errorf("delete patient snapshots: %w", err)
		}
		if _, err := h.dlqStore.ScrubBySubject(txCtx, tx, cmd.GetPatientId()); err != nil {
			return fmt.Errorf("scrub reception DLQ: %w", err)
		}
		didErase = true
		return nil
	})
	if err == nil && didErase && h.cachingRing != nil {
		// Invalidate process-local key cache strictly post-commit.
		h.cachingRing.Invalidate()
	}
	return err
}
