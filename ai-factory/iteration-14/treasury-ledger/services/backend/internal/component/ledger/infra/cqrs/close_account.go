package cqrs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// CloseAccountHandler handles *cmdsv1.CloseAccount with an atomic balance check and snapshot load/save.
type CloseAccountHandler struct {
	rt *LedgerRuntime
}

// NewCloseAccountHandler constructs a CloseAccountHandler.
func NewCloseAccountHandler(rt *LedgerRuntime) *CloseAccountHandler {
	return &CloseAccountHandler{rt: rt}
}

// Handle checks account_balances FOR UPDATE inside the write transaction before emitting AccountClosed.
func (h *CloseAccountHandler) Handle(ctx context.Context, pb *cmdsv1.CloseAccount) error {
	if pb == nil {
		return domain.ErrInvalidAccountRequest
	}
	accountID := strings.TrimSpace(pb.GetAccountId())
	if !shared.IsValidUUID(accountID) {
		return domain.ErrInvalidAccountRequest
	}
	closedAt, ok := timestamps.ToTime(pb.GetClosedAt())
	if !ok {
		closedAt = time.Now().UTC()
	}
	cmd := domain.CloseAccount{
		AccountID: accountID,
		ClosedBy:  strings.TrimSpace(pb.GetClosedBy()),
		Reason:    strings.TrimSpace(pb.GetReason()),
		ClosedAt:  closedAt,
	}

	return cqrspostgres.InTx(ctx, h.rt.RWDB, func(txCtx context.Context, tx pgx.Tx) error {
		var status string
		var balanceMinor int64
		err := tx.QueryRow(txCtx, `
			SELECT status, balance_minor
			FROM ledger.account_balances
			WHERE account_id = $1
			FOR UPDATE
		`, accountID).Scan(&status, &balanceMinor)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrAccountNotFound
		}
		if err != nil {
			return err
		}

		res, loadErr := h.rt.AccountSnapRepo.Load(txCtx, tx, accountID)
		if loadErr != nil {
			return loadErr
		}
		state := res.State
		state.Status = status
		state.BalanceMinor = balanceMinor

		emitted, decideErr := domain.DecideCloseAccount(state, cmd)
		if decideErr != nil || len(emitted) == 0 {
			return decideErr
		}
		if appendErr := h.rt.AccountRepo.AppendTx(txCtx, tx, accountID, res.StreamVersion, emitted); appendErr != nil {
			return appendErr
		}

		shouldSnap, snapErr := res.ShouldSnapshot(h.rt.AccountSnapPolicy, int64(len(emitted)))
		if snapErr != nil {
			return snapErr
		}
		if shouldSnap {
			updated := state
			for _, ev := range emitted {
				updated = domain.EvolveAccount(updated, ev)
			}
			// BestEffortSnapshotSave: false — errors roll back the transaction atomically.
			return h.rt.AccountSnapRepo.Save(txCtx, tx, accountID, res.StreamVersion+int64(len(emitted)), updated)
		}
		return nil
	})
}
