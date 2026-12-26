package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
)

type qryFunc[Q any, R any] func(ctx context.Context, q Q) (R, error)

func (f qryFunc[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

// RegisterQueryHandlers registers read-only transfers query handlers on bus.
func RegisterQueryHandlers(bus *query.Bus, pool *pgxpool.Pool) error {
	if err := query.Register(bus, qryFunc[*queriesv1.GetTransfer, *queriesv1.TransferView](func(ctx context.Context, q *queriesv1.GetTransfer) (*queriesv1.TransferView, error) {
		var view *queriesv1.TransferView
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			row := tx.QueryRow(ctx, `
				SELECT transfer_id, source_account_id, destination_account_id,
				       amount_cents, currency, account_last4, external_reference,
				       status, provider_event_id, failure_reason,
				       initiated_at, settled_at, failed_at
				FROM transfers.transfer_views
				WHERE transfer_id = $1`, q.GetTransferId())
			v, err := scanTransferView(row)
			if err != nil {
				return err
			}
			view = v
			return nil
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, public.ErrNotFound
			}
			return nil, fmt.Errorf("get transfer %s: %w", q.GetTransferId(), err)
		}
		return view, nil
	})); err != nil {
		return fmt.Errorf("register GetTransfer: %w", err)
	}

	if err := query.Register(bus, qryFunc[*queriesv1.ListTransfers, *queriesv1.TransferList](func(ctx context.Context, _ *queriesv1.ListTransfers) (*queriesv1.TransferList, error) {
		var list queriesv1.TransferList
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT transfer_id, source_account_id, destination_account_id,
				       amount_cents, currency, account_last4, external_reference,
				       status, provider_event_id, failure_reason,
				       initiated_at, settled_at, failed_at
				FROM transfers.transfer_views
				ORDER BY initiated_at DESC`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				v, err := scanTransferView(rows)
				if err != nil {
					return err
				}
				list.Transfers = append(list.Transfers, v)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, fmt.Errorf("list transfers: %w", err)
		}
		return &list, nil
	})); err != nil {
		return fmt.Errorf("register ListTransfers: %w", err)
	}

	return nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanTransferView(row scannable) (*queriesv1.TransferView, error) {
	var (
		v         queriesv1.TransferView
		initiated time.Time
		settled   *time.Time
		failed    *time.Time
	)
	if err := row.Scan(
		&v.TransferId, &v.SourceAccountId, &v.DestinationAccountId,
		&v.AmountCents, &v.Currency, &v.AccountLast4, &v.ExternalReference,
		&v.Status, &v.ProviderEventId, &v.FailureReason,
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
