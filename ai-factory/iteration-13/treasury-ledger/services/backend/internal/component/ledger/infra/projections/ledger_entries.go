package projections

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

var ledgerEntryNamespace = uuid.MustParse("c3e7d5a1-7a9b-4e82-9e52-24f4f1c9b111")

// LedgerEntriesProjection maintains ledger.ledger_entries inline inside
// the write transaction on JournalEntryPosted and ReversalJournalEntryPosted.
type LedgerEntriesProjection struct {
	codec *persistence.EventCodec
}

var _ cqrspostgres.Projection = (*LedgerEntriesProjection)(nil)

// NewLedgerEntriesProjection constructs a LedgerEntriesProjection.
func NewLedgerEntriesProjection(codec *persistence.EventCodec) (*LedgerEntriesProjection, error) {
	if codec == nil {
		return nil, fmt.Errorf("ledger_entries projection: codec must not be nil")
	}
	return &LedgerEntriesProjection{codec: codec}, nil
}

// Name returns the projection name.
func (*LedgerEntriesProjection) Name() string { return "ledger_entries" }

// Handle inserts balanced debit and credit legs for JournalEntryPosted and
// ReversalJournalEntryPosted.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection signature
func (p *LedgerEntriesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode event %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}

	switch ev := decoded[0].(type) {
	case eventsv1.JournalEntryPosted:
		return insertBalancedLegs(ctx, tx, ev.JournalEntryID, ev.TransferID, ev.DebitAccountID, ev.CreditAccountID,
			ev.AmountMinor, ev.Currency, ev.ProviderRef, domain.EntryTypeSettlement, nil, ev.PostedAt)
	case eventsv1.ReversalJournalEntryPosted:
		reason := ev.Reason
		return insertBalancedLegs(ctx, tx, ev.JournalEntryID, ev.TransferID, ev.DebitAccountID, ev.CreditAccountID,
			ev.AmountMinor, ev.Currency, ev.ProviderRef, domain.EntryTypeReversal, &reason, ev.PostedAt)
	default:
		return nil
	}
}

func insertBalancedLegs(
	ctx context.Context,
	tx pgx.Tx,
	journalEntryID, transferID, debitAccountID, creditAccountID string,
	amountMinor int64,
	currency, providerRef, entryType string,
	reversalReason *string,
	postedAt time.Time,
) error {
	debitID := uuid.NewSHA1(ledgerEntryNamespace, []byte(journalEntryID+":debit")).String()
	creditID := uuid.NewSHA1(ledgerEntryNamespace, []byte(journalEntryID+":credit")).String()

	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger.ledger_entries (
			entry_id, journal_entry_id, transfer_id, account_id, direction,
			amount_minor, currency, provider_ref, entry_type, reversal_reason, posted_at
		) VALUES ($1, $2, $3, $4, 'debit', $5, $6, $7, $8, $9, $10)
		ON CONFLICT (journal_entry_id, direction) DO NOTHING
	`, debitID, journalEntryID, transferID, debitAccountID,
		amountMinor, currency, providerRef, entryType, reversalReason, postedAt); err != nil {
		return fmt.Errorf("insert debit ledger entry: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger.ledger_entries (
			entry_id, journal_entry_id, transfer_id, account_id, direction,
			amount_minor, currency, provider_ref, entry_type, reversal_reason, posted_at
		) VALUES ($1, $2, $3, $4, 'credit', $5, $6, $7, $8, $9, $10)
		ON CONFLICT (journal_entry_id, direction) DO NOTHING
	`, creditID, journalEntryID, transferID, creditAccountID,
		amountMinor, currency, providerRef, entryType, reversalReason, postedAt); err != nil {
		return fmt.Errorf("insert credit ledger entry: %w", err)
	}
	return nil
}
