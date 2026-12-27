package cqrs

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferpersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// EraseBankDetailsHandler crypto-shreds sensitive bank details atomically inside one transaction
// and invalidates the local CachingKeyring strictly post-commit.
type EraseBankDetailsHandler struct {
	rt *TransferRuntime
}

// NewEraseBankDetailsHandler constructs an EraseBankDetailsHandler.
func NewEraseBankDetailsHandler(rt *TransferRuntime) *EraseBankDetailsHandler {
	return &EraseBankDetailsHandler{rt: rt}
}

// Handle destroys subject DEKs, deletes encrypted snapshots, appends TransferBankDetailsErased,
// and invalidates the KEK cache after commit.
func (h *EraseBankDetailsHandler) Handle(ctx context.Context, pb *cmdsv1.EraseBankDetails) error {
	if pb == nil {
		return domain.ErrInvalidTransferRequest
	}
	erasedAt, ok := timestamps.ToTime(pb.GetErasedAt())
	if !ok {
		erasedAt = time.Now().UTC()
	}
	cmd := domain.EraseBankDetails{
		TransferID: strings.TrimSpace(pb.GetTransferId()),
		ErasedBy:   strings.TrimSpace(pb.GetErasedBy()),
		ErasedAt:   erasedAt,
	}

	erased := false
	err := cqrspostgres.InTx(ctx, h.rt.RWDB, func(txCtx context.Context, tx pgx.Tx) error {
		history, ver, loadErr := h.rt.Repo.LoadTx(txCtx, tx, cmd.TransferID)
		if loadErr != nil {
			return loadErr
		}
		state := domain.InitialTransfer(cmd.TransferID)
		for _, ev := range history {
			state = domain.EvolveTransfer(state, ev)
		}
		emitted, decideErr := domain.DecideEraseBankDetails(state, cmd)
		if decideErr != nil || len(emitted) == 0 {
			return decideErr
		}
		if err := h.rt.KeyStore.DestroyKeys(txCtx, tx, transferpersist.EncryptionScopeBankDetails, cmd.TransferID); err != nil {
			return err
		}
		if err := h.rt.SnapStore.Delete(txCtx, tx, transferpersist.StreamTypeTransfer, cmd.TransferID); err != nil {
			return err
		}
		erased = true
		return h.rt.Repo.AppendTx(txCtx, tx, cmd.TransferID, ver, emitted)
	})
	if err == nil && erased && h.rt.CachingKeyring != nil {
		// Strictly post-commit cache invalidation.
		h.rt.CachingKeyring.Invalidate()
	}
	return err
}
