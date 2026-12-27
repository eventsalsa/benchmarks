package cqrs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// GetTransferHandler serves *queriesv1.GetTransfer strictly from transfers.transfer_summaries.
type GetTransferHandler struct {
	roDB cqrspostgres.TxBeginner
}

// NewGetTransferHandler constructs a GetTransferHandler.
func NewGetTransferHandler(roDB cqrspostgres.TxBeginner) *GetTransferHandler {
	return &GetTransferHandler{roDB: roDB}
}

// Handle executes the read-only transfer lookup.
func (h *GetTransferHandler) Handle(ctx context.Context, q *queriesv1.GetTransfer) (*queriesv1.TransferSummary, error) {
	if q == nil || !shared.IsValidUUID(strings.TrimSpace(q.GetTransferId())) {
		return nil, public.ErrInvalidRequest
	}
	id := strings.TrimSpace(q.GetTransferId())

	var out queriesv1.TransferSummary
	var createdAt, updatedAt time.Time
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(txCtx, `
			SELECT transfer_id, source_account_id, destination_account_id,
			       destination_account_last4, amount_minor, currency,
			       idempotency_key, status, provider_ref, failure_reason_code,
			       journal_entry_id, initiated_by, bank_details_erased,
			       version, created_at, updated_at
			FROM transfers.transfer_summaries
			WHERE transfer_id = $1
		`, id).Scan(
			&out.TransferId, &out.SourceAccountId, &out.DestinationAccountId,
			&out.DestinationAccountLast4, &out.AmountMinor, &out.Currency,
			&out.IdempotencyKey, &out.Status, &out.ProviderRef, &out.FailureReasonCode,
			&out.JournalEntryId, &out.InitiatedBy, &out.BankDetailsErased,
			&out.Version, &createdAt, &updatedAt,
		)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out.CreatedAt = timestamps.FromTime(createdAt)
	out.UpdatedAt = timestamps.FromTime(updatedAt)
	return &out, nil
}
