package cqrs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// QueryHandlers serves read queries over transfers.transfer_summaries using
// an explicit read-only transaction scoped to transfers_ro.
type QueryHandlers struct {
	roDB cqrspostgres.TxBeginner
}

// NewQueryHandlers constructs transfers QueryHandlers.
func NewQueryHandlers(roDB cqrspostgres.TxBeginner) (*QueryHandlers, error) {
	if roDB == nil {
		return nil, fmt.Errorf("transfers QueryHandlers: roDB must not be nil")
	}
	return &QueryHandlers{roDB: roDB}, nil
}

// RegisterAll binds all transfers query handlers to bus.
func (h *QueryHandlers) RegisterAll(bus *query.Bus) error {
	if err := query.Register(bus, query.Func[*transfersqueriesv1.GetTransfer, *transfersqueriesv1.TransferSummary](h.GetTransfer)); err != nil {
		return err
	}
	return query.Register(bus, query.Func[*transfersqueriesv1.ListTransfers, *transfersqueriesv1.ListTransfersResult](h.ListTransfers))
}

type transferScanner interface {
	Scan(dest ...any) error
}

func scanTransferSummary(row transferScanner) (*transfersqueriesv1.TransferSummary, error) {
	var (
		out       transfersqueriesv1.TransferSummary
		ref       *string
		appReason *string
		appAt     *time.Time
		rejReason *string
		rejAt     *time.Time
		revAt     *time.Time
		createdAt time.Time
		updatedAt time.Time
	)
	if err := row.Scan(
		&out.TransferId, &out.SourceAccountId, &out.DestinationAccountId,
		&out.BeneficiaryName, &out.BeneficiaryAccountLast4, &out.BeneficiaryRoutingLast4,
		&out.AmountMinor, &out.Currency, &ref, &out.IdempotencyKey,
		&out.Status, &out.ProviderRef, &out.FailureReason, &out.CancelReason,
		&out.CreatedBy, &out.RequiresApproval,
		&out.ApprovedBy, &appReason, &appAt,
		&out.RejectedBy, &rejReason, &rejAt,
		&out.ReversedBy, &out.ReversalReason, &revAt,
		&out.Version, &createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	out.Reference = ref
	out.ApprovalReason = appReason
	if appAt != nil {
		out.ApprovedAt = timestamppb.New(appAt.UTC())
	}
	out.RejectionReason = rejReason
	if rejAt != nil {
		out.RejectedAt = timestamppb.New(rejAt.UTC())
	}
	if revAt != nil {
		out.ReversedAt = timestamppb.New(revAt.UTC())
	}
	out.CreatedAt = timestamppb.New(createdAt.UTC())
	out.UpdatedAt = timestamppb.New(updatedAt.UTC())
	return &out, nil
}

const selectTransferColumns = `
	transfer_id::text, source_account_id::text, destination_account_id::text,
	beneficiary_name, beneficiary_account_last4, beneficiary_routing_last4,
	amount_minor, currency, reference, idempotency_key,
	status, provider_ref, failure_reason, cancel_reason,
	created_by, requires_approval,
	approved_by, approval_reason, approved_at,
	rejected_by, rejection_reason, rejected_at,
	reversed_by, reversal_reason, reversed_at,
	version, created_at, updated_at`

// GetTransfer fetches a single masked TransferSummary by ID.
func (h *QueryHandlers) GetTransfer(ctx context.Context, q *transfersqueriesv1.GetTransfer) (*transfersqueriesv1.TransferSummary, error) {
	if q == nil {
		return nil, public.ErrInvalidTransferRequest
	}
	if _, err := uuid.Parse(q.GetTransferId()); err != nil {
		return nil, public.ErrInvalidTransferRequest
	}
	var out *transfersqueriesv1.TransferSummary
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(txCtx, `SELECT`+selectTransferColumns+` FROM transfers.transfer_summaries WHERE transfer_id = $1`, q.GetTransferId())
		item, scanErr := scanTransferSummary(row)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrTransferNotFound
		}
		if scanErr != nil {
			return scanErr
		}
		out = item
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListTransfers returns paginated masked transfer summaries.
func (h *QueryHandlers) ListTransfers(ctx context.Context, q *transfersqueriesv1.ListTransfers) (*transfersqueriesv1.ListTransfersResult, error) {
	if q == nil {
		return nil, public.ErrInvalidTransferRequest
	}
	limit := int(q.GetLimit())
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	offset := int(q.GetOffset())
	if offset < 0 {
		offset = 0
	}
	status := strings.TrimSpace(q.GetStatus())

	result := &transfersqueriesv1.ListTransfersResult{}
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			rows pgx.Rows
			err  error
		)
		if status != "" {
			if err = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM transfers.transfer_summaries WHERE status = $1`, status).Scan(&result.Total); err != nil {
				return err
			}
			rows, err = tx.Query(txCtx, `SELECT`+selectTransferColumns+`
				FROM transfers.transfer_summaries
				WHERE status = $1
				ORDER BY created_at DESC, transfer_id DESC
				LIMIT $2 OFFSET $3
			`, status, limit, offset)
		} else {
			if err = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM transfers.transfer_summaries`).Scan(&result.Total); err != nil {
				return err
			}
			rows, err = tx.Query(txCtx, `SELECT`+selectTransferColumns+`
				FROM transfers.transfer_summaries
				ORDER BY created_at DESC, transfer_id DESC
				LIMIT $1 OFFSET $2
			`, limit, offset)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, scanErr := scanTransferSummary(rows)
			if scanErr != nil {
				return scanErr
			}
			result.Transfers = append(result.Transfers, item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
