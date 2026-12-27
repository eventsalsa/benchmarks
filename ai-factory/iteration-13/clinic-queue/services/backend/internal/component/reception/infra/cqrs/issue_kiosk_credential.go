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
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// IssueKioskCredentialHandler issues a new kiosk credential using a keyed HMAC verifier hash.
type IssueKioskCredentialHandler struct {
	db        cqrspostgres.TxBeginner
	repo      *cqrspostgres.EventRepository[any]
	hasher    *reccrypto.KioskSecretHasher
	snapStore snapshot.Store
	snapCodec snapshot.Codec[domain.KioskCredential]
	snapPol   snapshot.Policy
}

// NewIssueKioskCredentialHandler constructs IssueKioskCredentialHandler.
func NewIssueKioskCredentialHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	hasher *reccrypto.KioskSecretHasher,
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[domain.KioskCredential],
	snapPol snapshot.Policy,
) *IssueKioskCredentialHandler {
	return &IssueKioskCredentialHandler{
		db:        db,
		repo:      repo,
		hasher:    hasher,
		snapStore: snapStore,
		snapCodec: snapCodec,
		snapPol:   snapPol,
	}
}

// Handle locks patient_directory FOR UPDATE to verify active status atomically against erasure.
func (h *IssueKioskCredentialHandler) Handle(ctx context.Context, cmd *commandsv1.IssueKioskCredential) error {
	if cmd == nil {
		return domain.ErrInvalidCredentialRequest
	}
	if _, err := uuid.Parse(cmd.GetCredentialId()); err != nil {
		return domain.ErrInvalidCredentialRequest
	}
	if _, err := uuid.Parse(cmd.GetPatientId()); err != nil {
		return domain.ErrPatientNotActive
	}
	if cmd.GetSecret() == "" || cmd.GetExpiresAt() == nil {
		return domain.ErrInvalidCredentialRequest
	}
	issuedAt := time.Now().UTC()
	if cmd.GetIssuedAt() != nil {
		issuedAt = cmd.GetIssuedAt().AsTime().UTC()
	}
	expiresAt := cmd.GetExpiresAt().AsTime().UTC()
	verifierHash := h.hasher.Hash(cmd.GetSecret())

	return cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		var erased bool
		err := tx.QueryRow(txCtx, `
			SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE
		`, cmd.GetPatientId()).Scan(&erased)
		patientActive := false
		if err == nil {
			patientActive = !erased
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lookup patient_directory: %w", err)
		}

		history, ver, err := h.repo.LoadTx(txCtx, tx, cmd.GetCredentialId())
		if err != nil {
			return err
		}
		state := foldEvents(domain.InitialKioskCredential(cmd.GetCredentialId()), history, domain.EvolveKioskCredential)

		emitted, err := domain.DecideIssueKioskCredential(state, domain.IssueKioskCredential{
			CredentialID:  cmd.GetCredentialId(),
			PatientID:     cmd.GetPatientId(),
			VerifierHash:  verifierHash,
			ExpiresAt:     expiresAt,
			IssuedAt:      issuedAt,
			PatientActive: patientActive,
		})
		if err != nil || len(emitted) == 0 {
			return err
		}

		if err := h.repo.AppendTx(txCtx, tx, cmd.GetCredentialId(), ver, emitted); err != nil {
			return err
		}
		newState := foldEvents(state, emitted, domain.EvolveKioskCredential)
		return saveSnapshotIfDue(
			txCtx, tx, h.snapStore, h.snapCodec, h.snapPol,
			persistence.StreamTypeKioskCredential, cmd.GetCredentialId(), persistence.SnapshotSchemaVersion,
			ver, 0, int64(len(emitted)), newState,
		)
	})
}
