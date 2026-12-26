package projections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
)

// TransferViewsProjection maintains transfers.transfer_views inline inside the write tx.
type TransferViewsProjection struct{}

// Apply projects a single committed transfer event into transfers.transfer_views.
// Stores masked banking metadata only; never plaintext account or routing numbers.
func (p TransferViewsProjection) Apply(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent, decoded any) error {
	switch ev := decoded.(type) {
	case eventsv1.TransferInitiated:
		_, err := tx.Exec(ctx, `
			INSERT INTO transfers.transfer_views (
				transfer_id, source_account_id, destination_account_id,
				amount_cents, currency, status,
				account_number_masked, routing_number_masked,
				initiated_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (transfer_id) DO NOTHING
		`, ev.TransferID.String(), ev.SourceAccountID.String(), ev.DestinationAccountID.String(),
			ev.AmountCents, ev.Currency, string(domain.StatusPending),
			domain.MaskLast4(ev.AccountNumber), domain.MaskLast4(ev.RoutingNumber),
			ev.InitiatedAt, pe.StreamVersion)
		return err
	case eventsv1.TransferSettled:
		_, err := tx.Exec(ctx, `
			UPDATE transfers.transfer_views
			SET status = $2, provider_reference = $3, settled_at = $4, version = $5
			WHERE transfer_id = $1 AND version < $5
		`, ev.TransferID.String(), string(domain.StatusSettled), ev.ProviderReference, ev.SettledAt, pe.StreamVersion)
		return err
	case eventsv1.TransferFailed:
		_, err := tx.Exec(ctx, `
			UPDATE transfers.transfer_views
			SET status = $2, provider_reference = $3, failure_reason = $4, failed_at = $5, version = $6
			WHERE transfer_id = $1 AND version < $6
		`, ev.TransferID.String(), string(domain.StatusFailed), ev.ProviderReference, ev.Reason, ev.FailedAt, pe.StreamVersion)
		return err
	default:
		return nil
	}
}

// Reader executes presentation queries against transfers.transfer_views.
type Reader struct {
	pool *pgxpool.Pool
}

// NewReader returns a new transfers read-model query reader.
func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{pool: pool}
}

// GetTransfer returns a single masked transfer view or nil if not found.
func (r *Reader) GetTransfer(ctx context.Context, transferID string) (*queriesv1.TransferView, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT transfer_id::text, source_account_id::text, destination_account_id::text,
		       amount_cents, currency, status,
		       account_number_masked, routing_number_masked,
		       provider_reference, failure_reason,
		       initiated_at, settled_at, failed_at
		FROM transfers.transfer_views
		WHERE transfer_id = $1::uuid
	`, transferID)

	v, err := scanTransferView(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get transfer %s: %w", transferID, err)
	}
	return v, nil
}

// ListTransfers returns up to limit masked transfer views ordered newest first.
func (r *Reader) ListTransfers(ctx context.Context, limit int32) ([]*queriesv1.TransferView, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT transfer_id::text, source_account_id::text, destination_account_id::text,
		       amount_cents, currency, status,
		       account_number_masked, routing_number_masked,
		       provider_reference, failure_reason,
		       initiated_at, settled_at, failed_at
		FROM transfers.transfer_views
		ORDER BY initiated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list transfers: %w", err)
	}
	defer rows.Close()

	var out []*queriesv1.TransferView
	for rows.Next() {
		v, err := scanTransferView(rows)
		if err != nil {
			return nil, fmt.Errorf("scan transfer view: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanTransferView(s scanner) (*queriesv1.TransferView, error) {
	var (
		v         queriesv1.TransferView
		initiated time.Time
		settled   *time.Time
		failed    *time.Time
	)
	if err := s.Scan(
		&v.TransferId, &v.SourceAccountId, &v.DestinationAccountId,
		&v.AmountCents, &v.Currency, &v.Status,
		&v.AccountNumberMasked, &v.RoutingNumberMasked,
		&v.ProviderReference, &v.FailureReason,
		&initiated, &settled, &failed,
	); err != nil {
		return nil, err
	}
	v.InitiatedAt = timestamppb.New(initiated.UTC())
	if settled != nil {
		v.SettledAt = timestamppb.New(settled.UTC())
	}
	if failed != nil {
		v.FailedAt = timestamppb.New(failed.UTC())
	}
	return &v, nil
}
