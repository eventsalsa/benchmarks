package cqrs

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

const (
	defaultTransferLimit = 20
	maxTransferLimit     = 100
)

var transfersPSQL = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// ListTransfersHandler serves paginated, filtered *queriesv1.ListTransfers queries using Squirrel.
type ListTransfersHandler struct {
	roDB cqrspostgres.TxBeginner
}

// NewListTransfersHandler constructs a ListTransfersHandler.
func NewListTransfersHandler(roDB cqrspostgres.TxBeginner) *ListTransfersHandler {
	return &ListTransfersHandler{roDB: roDB}
}

// Handle executes the read-only list query under a consistent RepeatableRead snapshot.
func (h *ListTransfersHandler) Handle(ctx context.Context, q *queriesv1.ListTransfers) (*queriesv1.ListTransfersResponse, error) {
	if q == nil {
		return nil, public.ErrInvalidRequest
	}
	limit := int(q.GetLimit())
	if limit == 0 {
		limit = defaultTransferLimit
	}
	offset := int(q.GetOffset())
	if limit < 1 || limit > maxTransferLimit || offset < 0 {
		return nil, public.ErrInvalidRequest
	}

	preds := make(sq.And, 0, 2)
	if s := strings.TrimSpace(q.GetStatus()); s != "" {
		preds = append(preds, sq.Eq{"status": s})
	}
	if c := strings.TrimSpace(q.GetCurrency()); c != "" {
		preds = append(preds, sq.Eq{"currency": c})
	}

	listSQL, listArgs, err := transfersPSQL.
		Select(
			"transfer_id", "source_account_id", "destination_account_id",
			"destination_account_last4", "amount_minor", "currency",
			"idempotency_key", "status", "provider_ref", "failure_reason_code",
			"journal_entry_id", "initiated_by", "bank_details_erased",
			"requires_approval", "approved_by", "approval_reason", "approved_at",
			"rejected_by", "rejection_reason", "rejected_at",
			"reversed_by", "reversal_reason", "reversed_at", "reversal_journal_entry_id",
			"version", "created_at", "updated_at",
		).
		From("transfers.transfer_summaries").
		Where(preds).
		OrderBy("created_at DESC", "transfer_id DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build list transfers SQL: %w", err)
	}

	countSQL, countArgs, err := transfersPSQL.
		Select("COUNT(*)").
		From("transfers.transfer_summaries").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build count transfers SQL: %w", err)
	}

	resp := &queriesv1.ListTransfersResponse{
		Items: make([]*queriesv1.TransferSummary, 0),
	}
	err = pgx.BeginTxFunc(ctx, h.roDB, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
		IsoLevel:   pgx.RepeatableRead,
	}, func(tx pgx.Tx) error {
		if cErr := tx.QueryRow(ctx, countSQL, countArgs...).Scan(&resp.Total); cErr != nil {
			return cErr
		}
		rows, qErr := tx.Query(ctx, listSQL, listArgs...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var item queriesv1.TransferSummary
			var createdAt, updatedAt time.Time
			var approvedAt, rejectedAt, reversedAt *time.Time
			if sErr := rows.Scan(
				&item.TransferId, &item.SourceAccountId, &item.DestinationAccountId,
				&item.DestinationAccountLast4, &item.AmountMinor, &item.Currency,
				&item.IdempotencyKey, &item.Status, &item.ProviderRef, &item.FailureReasonCode,
				&item.JournalEntryId, &item.InitiatedBy, &item.BankDetailsErased,
				&item.RequiresApproval, &item.ApprovedBy, &item.ApprovalReason, &approvedAt,
				&item.RejectedBy, &item.RejectionReason, &rejectedAt,
				&item.ReversedBy, &item.ReversalReason, &reversedAt, &item.ReversalJournalEntryId,
				&item.Version, &createdAt, &updatedAt,
			); sErr != nil {
				return sErr
			}
			item.CreatedAt = timestamps.FromTime(createdAt)
			item.UpdatedAt = timestamps.FromTime(updatedAt)
			if approvedAt != nil {
				item.ApprovedAt = timestamps.FromTime(*approvedAt)
			}
			if rejectedAt != nil {
				item.RejectedAt = timestamps.FromTime(*rejectedAt)
			}
			if reversedAt != nil {
				item.ReversedAt = timestamps.FromTime(*reversedAt)
			}
			resp.Items = append(resp.Items, &item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}
