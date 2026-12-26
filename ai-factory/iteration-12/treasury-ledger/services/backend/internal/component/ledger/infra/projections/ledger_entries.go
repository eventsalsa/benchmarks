package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// LedgerEntriesProjection inserts balanced debit (-amount_cents) and credit
// (+amount_cents) legs inline inside the JournalEntry write transaction.
type LedgerEntriesProjection struct{}

// NewLedgerEntriesProjection creates a new inline LedgerEntriesProjection.
func NewLedgerEntriesProjection() *LedgerEntriesProjection {
	return &LedgerEntriesProjection{}
}

// Name returns the projection name matching specs/ledger/ledger.choreo.
func (p *LedgerEntriesProjection) Name() string {
	return "ledger_entries"
}

// Handle persists both legs of a JournalEntryPosted event atomically.
func (p *LedgerEntriesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.EventType != "JournalEntryPosted" {
		return nil
	}
	var e eventsv1.JournalEntryPosted
	if err := json.Unmarshal(pe.Payload, &e); err != nil {
		return fmt.Errorf("ledger_entries decode JournalEntryPosted: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger.ledger_entries (
			entry_id, transfer_id, account_id, direction, amount_cents, currency, posted_at
		) VALUES ($1,$2,$3,'debit',$4,$5,$6)
		ON CONFLICT (entry_id, direction) DO NOTHING`,
		e.EntryID, e.TransferID, e.SourceAccountID, -e.AmountCents, e.Currency, e.PostedAt.UTC(),
	); err != nil {
		return fmt.Errorf("insert debit leg: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger.ledger_entries (
			entry_id, transfer_id, account_id, direction, amount_cents, currency, posted_at
		) VALUES ($1,$2,$3,'credit',$4,$5,$6)
		ON CONFLICT (entry_id, direction) DO NOTHING`,
		e.EntryID, e.TransferID, e.DestinationAccountID, e.AmountCents, e.Currency, e.PostedAt.UTC(),
	); err != nil {
		return fmt.Errorf("insert credit leg: %w", err)
	}

	return nil
}
