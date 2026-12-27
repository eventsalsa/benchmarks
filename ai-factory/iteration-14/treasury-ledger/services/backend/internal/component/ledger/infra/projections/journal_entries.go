package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// LedgerEntriesProjection updates ledger.journal_entries and ledger.journal_lines inline.
type LedgerEntriesProjection struct {
	decoder *persistence.Decoder
}

var _ cqrspostgres.Projection = (*LedgerEntriesProjection)(nil)

// NewLedgerEntriesProjection constructs a LedgerEntriesProjection using the generated upcasting decoder.
func NewLedgerEntriesProjection() (*LedgerEntriesProjection, error) {
	dec, err := persistence.NewEventDecoder()
	if err != nil {
		return nil, err
	}
	return &LedgerEntriesProjection{decoder: dec}, nil
}

// Handle inserts the posted entry header (including entry_type and reverses_entry_id) and legs inside the append transaction.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection interface.
func (p *LedgerEntriesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.EventType != "JournalEntryPosted" {
		return nil
	}
	dec := p.decoder
	if dec == nil {
		var err error
		dec, err = persistence.NewEventDecoder()
		if err != nil {
			return err
		}
	}
	ev, err := dec.Decode(pe)
	if err != nil {
		return fmt.Errorf("decode ledger event %s: %w", pe.EventType, err)
	}
	e, ok := ev.(eventsv2.JournalEntryPosted)
	if !ok {
		return fmt.Errorf("unexpected event type %T for JournalEntryPosted", ev)
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO ledger.journal_entries (
			entry_id, source_transfer_id, entry_type, reverses_entry_id,
			idempotency_key, currency, total_minor, description, posted_by, posted_at, version
		) VALUES (
			$1, $2, $3, $4,
			$5, $6, $7, $8, $9, $10, $11
		)
		ON CONFLICT (entry_id) DO NOTHING
	`, e.EntryID, e.SourceTransferID, e.EntryType, e.ReversesEntryID,
		e.IdempotencyKey, e.Currency, e.TotalMinor, e.Description, e.PostedBy, e.PostedAt.UTC(), pe.StreamVersion)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}

	for _, line := range e.Lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger.journal_lines (
				entry_id, account_id, direction, amount_minor, currency
			) VALUES ($1, $2, $3, $4, $5)
		`, e.EntryID, line.AccountID, line.Direction, line.AmountMinor, line.Currency); err != nil {
			return err
		}
	}
	return nil
}
