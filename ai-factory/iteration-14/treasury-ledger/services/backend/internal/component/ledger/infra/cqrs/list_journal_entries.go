package cqrs

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// ListJournalEntriesHandler serves paginated *queriesv1.ListJournalEntries queries using Squirrel.
type ListJournalEntriesHandler struct {
	roDB cqrspostgres.TxBeginner
}

// NewListJournalEntriesHandler constructs a ListJournalEntriesHandler.
func NewListJournalEntriesHandler(roDB cqrspostgres.TxBeginner) *ListJournalEntriesHandler {
	return &ListJournalEntriesHandler{roDB: roDB}
}

// Handle executes the read-only list query with composable dynamic filters and batched leg loading under RepeatableRead.
func (h *ListJournalEntriesHandler) Handle(ctx context.Context, q *queriesv1.ListJournalEntries) (*queriesv1.ListJournalEntriesResponse, error) {
	if q == nil {
		return nil, public.ErrInvalidRequest
	}
	limit := int(q.GetLimit())
	if limit == 0 {
		limit = defaultLedgerLimit
	}
	offset := int(q.GetOffset())
	if limit < 1 || limit > maxLedgerLimit || offset < 0 {
		return nil, public.ErrInvalidRequest
	}

	preds := make(sq.And, 0, 6)
	if acctID := strings.TrimSpace(q.GetAccountId()); acctID != "" {
		if !shared.IsValidUUID(acctID) {
			return nil, public.ErrInvalidRequest
		}
		preds = append(preds, sq.Expr(
			"EXISTS (SELECT 1 FROM ledger.journal_lines jl WHERE jl.entry_id = je.entry_id AND jl.account_id = ?)",
			acctID,
		))
	}
	if src := strings.TrimSpace(q.GetSourceTransferId()); src != "" {
		if !shared.IsValidUUID(src) {
			return nil, public.ErrInvalidRequest
		}
		preds = append(preds, sq.Eq{"je.source_transfer_id": src})
	}
	if c := strings.TrimSpace(q.GetCurrency()); c != "" {
		if !shared.IsValidCurrency(c) {
			return nil, public.ErrInvalidRequest
		}
		preds = append(preds, sq.Eq{"je.currency": c})
	}
	if et := strings.TrimSpace(q.GetEntryType()); et != "" {
		if !domain.IsValidEntryType(et) {
			return nil, public.ErrInvalidRequest
		}
		preds = append(preds, sq.Eq{"je.entry_type": et})
	}

	var fromTime, toTime time.Time
	hasFrom := q.GetFrom() != nil
	hasTo := q.GetTo() != nil
	if hasFrom {
		if err := q.GetFrom().CheckValid(); err != nil {
			return nil, public.ErrInvalidRequest
		}
		fromTime = q.GetFrom().AsTime().UTC()
		preds = append(preds, sq.GtOrEq{"je.posted_at": fromTime})
	}
	if hasTo {
		if err := q.GetTo().CheckValid(); err != nil {
			return nil, public.ErrInvalidRequest
		}
		toTime = q.GetTo().AsTime().UTC()
		preds = append(preds, sq.LtOrEq{"je.posted_at": toTime})
	}
	if hasFrom && hasTo && fromTime.After(toTime) {
		return nil, public.ErrInvalidRequest
	}

	listSQL, listArgs, err := ledgerPSQL.
		Select(
			"je.entry_id", "je.source_transfer_id", "je.entry_type", "je.reverses_entry_id",
			"je.idempotency_key", "je.currency", "je.total_minor", "je.description",
			"je.posted_by", "je.posted_at",
		).
		From("ledger.journal_entries je").
		Where(preds).
		OrderBy("je.posted_at DESC", "je.entry_id ASC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build list journal entries SQL: %w", err)
	}

	countSQL, countArgs, err := ledgerPSQL.
		Select("COUNT(*)").
		From("ledger.journal_entries je").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build count journal entries SQL: %w", err)
	}

	resp := &queriesv1.ListJournalEntriesResponse{
		Items: make([]*queriesv1.JournalEntrySummary, 0),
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

		byID := make(map[string]*queriesv1.JournalEntrySummary)
		ids := make([]string, 0)
		for rows.Next() {
			var item queriesv1.JournalEntrySummary
			var srcTransfer *string
			var revEntry *string
			var postedAt time.Time
			if sErr := rows.Scan(
				&item.EntryId, &srcTransfer, &item.EntryType, &revEntry,
				&item.IdempotencyKey, &item.Currency, &item.TotalMinor, &item.Description,
				&item.PostedBy, &postedAt,
			); sErr != nil {
				return sErr
			}
			if srcTransfer != nil {
				item.SourceTransferId = *srcTransfer
			}
			if revEntry != nil {
				item.ReversesEntryId = *revEntry
			}
			item.PostedAt = timestamps.FromTime(postedAt)
			item.Lines = make([]*queriesv1.JournalLine, 0)
			resp.Items = append(resp.Items, &item)
			byID[item.EntryId] = &item
			ids = append(ids, item.EntryId)
		}
		if rErr := rows.Err(); rErr != nil {
			return rErr
		}
		if len(ids) == 0 {
			return nil
		}

		lineRows, lErr := tx.Query(ctx, `
			SELECT entry_id, account_id, direction, amount_minor, currency
			FROM ledger.journal_lines
			WHERE entry_id = ANY($1::uuid[])
			ORDER BY entry_id ASC, line_id ASC
		`, ids)
		if lErr != nil {
			return lErr
		}
		defer lineRows.Close()
		for lineRows.Next() {
			var entryID string
			var line queriesv1.JournalLine
			if sErr := lineRows.Scan(&entryID, &line.AccountId, &line.Direction, &line.AmountMinor, &line.Currency); sErr != nil {
				return sErr
			}
			if parent, ok := byID[entryID]; ok {
				parent.Lines = append(parent.Lines, &line)
			}
		}
		return lineRows.Err()
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}
