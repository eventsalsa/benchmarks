package cqrs

import (
	"context"
	"errors"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	queries "example.com/treasury-ledger/internal/component/transfers/public/queries/v1"
)

// RegisterQueries binds all transfers public queries onto the bus.
func RegisterQueries(bus *query.Bus, pool *pgxpool.Pool) error {
	return query.Register[queries.GetTransfer, queries.TransferSummary](bus, &GetTransferHandler{pool: pool})
}

// GetTransferHandler reads transfer summaries.
type GetTransferHandler struct {
	pool *pgxpool.Pool
}

// Handle implements query.Handler.
func (h *GetTransferHandler) Handle(ctx context.Context, q queries.GetTransfer) (queries.TransferSummary, error) {
	var out queries.TransferSummary
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var (
			providerRef pgtype.Text
			failureCode pgtype.Text
			settledAt   pgtype.Timestamptz
			failedAt    pgtype.Timestamptz
			createdAt   time.Time
			updatedAt   time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT transfer_id, customer_id, status, amount_minor, currency,
			       source_account_last4, destination_account_last4,
			       provider_reference, failure_code, created_at, updated_at, settled_at, failed_at
			FROM transfers.transfer_summaries
			WHERE transfer_id = $1
		`, q.TransferID).Scan(
			&out.TransferID, &out.CustomerID, &out.Status, &out.AmountMinor, &out.Currency,
			&out.SourceAccountLast4, &out.DestinationAccountLast4,
			&providerRef, &failureCode, &createdAt, &updatedAt, &settledAt, &failedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return transferspublic.ErrTransferNotFound
		}
		if err != nil {
			return err
		}
		out.CreatedAt = createdAt
		out.UpdatedAt = updatedAt
		if providerRef.Valid {
			value := providerRef.String
			out.ProviderReference = &value
		}
		if failureCode.Valid {
			value := failureCode.String
			out.FailureCode = &value
		}
		if settledAt.Valid {
			value := settledAt.Time
			out.SettledAt = &value
		}
		if failedAt.Valid {
			value := failedAt.Time
			out.FailedAt = &value
		}
		return nil
	})
	if err != nil {
		return queries.TransferSummary{}, MapError(err)
	}
	return out, nil
}
