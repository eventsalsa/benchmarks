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
	"github.com/example/treasury-ledger/services/backend/internal/shared/pgerr"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// InitiateTransferHandler handles *cmdsv1.InitiateTransfer inside one explicit write transaction.
// It creates the erasable subject DEK strictly inside InitiateTransfer before appending.
type InitiateTransferHandler struct {
	rt                     *TransferRuntime
	approvalThresholdMinor int64
}

// NewInitiateTransferHandler constructs an InitiateTransferHandler using the given approval threshold.
func NewInitiateTransferHandler(rt *TransferRuntime, approvalThresholdMinor int64) *InitiateTransferHandler {
	return &InitiateTransferHandler{
		rt:                     rt,
		approvalThresholdMinor: approvalThresholdMinor,
	}
}

// Handle validates and persists a new Transfer, creating its subject DEK atomically.
func (h *InitiateTransferHandler) Handle(ctx context.Context, pb *cmdsv1.InitiateTransfer) error {
	if pb == nil {
		return domain.ErrInvalidTransferRequest
	}
	initiatedAt, ok := timestamps.ToTime(pb.GetInitiatedAt())
	if !ok {
		initiatedAt = time.Now().UTC()
	}
	cmd := domain.InitiateTransfer{
		TransferID:               strings.TrimSpace(pb.GetTransferId()),
		SourceAccountID:          strings.TrimSpace(pb.GetSourceAccountId()),
		DestinationAccountID:     strings.TrimSpace(pb.GetDestinationAccountId()),
		DestinationAccountNumber: pb.GetDestinationAccountNumber(),
		DestinationRoutingNumber: pb.GetDestinationRoutingNumber(),
		AmountMinor:              pb.GetAmountMinor(),
		Currency:                 strings.TrimSpace(pb.GetCurrency()),
		IdempotencyKey:           strings.TrimSpace(pb.GetIdempotencyKey()),
		InitiatedBy:              strings.TrimSpace(pb.GetInitiatedBy()),
		InitiatedAt:              initiatedAt,
	}

	err := cqrspostgres.InTx(ctx, h.rt.RWDB, func(txCtx context.Context, tx pgx.Tx) error {
		history, ver, loadErr := h.rt.Repo.LoadTx(txCtx, tx, cmd.TransferID)
		if loadErr != nil {
			return loadErr
		}
		state := domain.InitialTransfer(cmd.TransferID)
		for _, ev := range history {
			state = domain.EvolveTransfer(state, ev)
		}
		emitted, decideErr := domain.DecideInitiateTransfer(state, cmd, h.approvalThresholdMinor)
		if decideErr != nil || len(emitted) == 0 {
			return decideErr
		}

		// Create the erasable DEK strictly during primary subject creation.
		if _, keyErr := h.rt.KeyStore.CreateKey(txCtx, tx, transferpersist.EncryptionScopeBankDetails, cmd.TransferID); keyErr != nil {
			return keyErr
		}

		return h.rt.Repo.AppendTx(txCtx, tx, cmd.TransferID, ver, emitted)
	})
	if pgerr.IsUniqueViolation(err) {
		return domain.ErrDuplicateIdempotencyKey
	}
	return err
}
