package cqrs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// GetJournalEntryHandler serves *queriesv1.GetJournalEntry from ledger.journal_entries and journal_lines.
type GetJournalEntryHandler struct {
	roDB cqrspostgres.TxBeginner
}

// NewGetJournalEntryHandler constructs a GetJournalEntryHandler.
func NewGetJournalEntryHandler(roDB cqrspostgres.TxBeginner) *GetJournalEntryHandler {
	return &GetJournalEntryHandler{roDB: roDB}
}

// Handle executes the read-only journal entry lookup with its legs.
func (h *GetJournalEntryHandler) Handle(ctx context.Context, q *queriesv1.GetJournalEntry) (*queriesv1.JournalEntrySummary, error) {
	if q == nil || !shared.IsValidUUID(strings.TrimSpace(q.GetEntryId())) {
		return nil, public.ErrInvalidRequest
	}
	id := strings.TrimSpace(q.GetEntryId())

	var out queriesv1.JournalEntrySummary
	var srcTransfer *string
	var revEntry *string
	var postedAt time.Time
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(txCtx, `
			SELECT entry_id, source_transfer_id, entry_type, reverses_entry_id,
			       idempotency_key, currency, total_minor, description, posted_by, posted_at
			FROM ledger.journal_entries
			WHERE entry_id = $1
		`, id).Scan(
			&out.EntryId, &srcTransfer, &out.EntryType, &revEntry,
			&out.IdempotencyKey, &out.Currency, &out.TotalMinor, &out.Description, &out.PostedBy, &postedAt,
		); err != nil {
			return err
		}
		if srcTransfer != nil {
			out.SourceTransferId = *srcTransfer
		}
		if revEntry != nil {
			out.ReversesEntryId = *revEntry
		}
		out.PostedAt = timestamps.FromTime(postedAt)

		rows, err := tx.Query(txCtx, `
			SELECT account_id, direction, amount_minor, currency
			FROM ledger.journal_lines
			WHERE entry_id = $1
			ORDER BY line_id ASC
		`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		out.Lines = make([]*queriesv1.JournalLine, 0)
		for rows.Next() {
			var line queriesv1.JournalLine
			if sErr := rows.Scan(&line.AccountId, &line.Direction, &line.AmountMinor, &line.Currency); sErr != nil {
				return sErr
			}
			out.Lines = append(out.Lines, &line)
		}
		return rows.Err()
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}
