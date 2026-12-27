package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// RegisterPatientHandler handles reception.commands.v1.RegisterPatient.
type RegisterPatientHandler struct {
	db        cqrspostgres.TxBeginner
	repo      *cqrspostgres.EventRepository[any]
	keyStore  *encpostgres.Store
	hasher    *hash.HMACHasher
	snapStore snapshot.Store
	snapCodec snapshot.Codec[domain.Patient]
	snapPol   snapshot.Policy
}

// NewRegisterPatientHandler constructs RegisterPatientHandler.
func NewRegisterPatientHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	keyStore *encpostgres.Store,
	hasher *hash.HMACHasher,
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[domain.Patient],
	snapPol snapshot.Policy,
) *RegisterPatientHandler {
	return &RegisterPatientHandler{
		db:        db,
		repo:      repo,
		keyStore:  keyStore,
		hasher:    hasher,
		snapStore: snapStore,
		snapCodec: snapCodec,
		snapPol:   snapPol,
	}
}

// Handle creates the patient DEK, checks email uniqueness, appends PatientRegistered, and updates patient_directory inline.
func (h *RegisterPatientHandler) Handle(ctx context.Context, cmd *commandsv1.RegisterPatient) error {
	if cmd == nil {
		return domain.ErrInvalidPatientDetails
	}
	if _, err := uuid.Parse(cmd.GetPatientId()); err != nil {
		return domain.ErrInvalidPatientDetails
	}
	regAt := time.Now().UTC()
	if cmd.GetRegisteredAt() != nil {
		regAt = cmd.GetRegisteredAt().AsTime().UTC()
	}

	return cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		history, ver, err := h.repo.LoadTx(txCtx, tx, cmd.GetPatientId())
		if err != nil {
			return err
		}
		state := foldEvents(domain.InitialPatient(cmd.GetPatientId()), history, domain.EvolvePatient)

		var emailExists bool
		if bidx := reccrypto.HashEmail(h.hasher, cmd.GetEmail()); bidx != nil {
			var found bool
			err := tx.QueryRow(txCtx, `
				SELECT EXISTS (SELECT 1 FROM reception.patient_directory WHERE email_bidx = $1)
			`, *bidx).Scan(&found)
			if err != nil {
				return fmt.Errorf("check email blind index: %w", err)
			}
			emailExists = found
		}

		emitted, err := domain.DecideRegisterPatient(state, domain.RegisterPatient{
			PatientID:    cmd.GetPatientId(),
			FullName:     cmd.GetFullName(),
			Email:        cmd.GetEmail(),
			Phone:        cmd.GetPhone(),
			DateOfBirth:  cmd.GetDateOfBirth(),
			RegisteredAt: regAt,
			EmailExists:  emailExists,
		})
		if err != nil || len(emitted) == 0 {
			return err
		}

		// Create the patient's erasable DEK exclusively on primary subject creation.
		if _, err := h.keyStore.CreateKey(txCtx, tx, reccrypto.ScopePatientPII, cmd.GetPatientId()); err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatientNotActive
			}
			return fmt.Errorf("create patient DEK: %w", err)
		}

		if err := h.repo.AppendTx(txCtx, tx, cmd.GetPatientId(), ver, emitted); err != nil {
			return err
		}
		newState := foldEvents(state, emitted, domain.EvolvePatient)
		return saveSnapshotIfDue(
			txCtx, tx, h.snapStore, h.snapCodec, h.snapPol,
			persistence.StreamTypePatient, cmd.GetPatientId(), persistence.SnapshotSchemaVersion,
			ver, 0, int64(len(emitted)), newState,
		)
	})
}
