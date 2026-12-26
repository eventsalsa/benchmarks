package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// JournalEntriesProjection is an async consumer.TxProjection populating ledger.journal_entries.
type JournalEntriesProjection struct{}

func NewJournalEntriesProjection() *JournalEntriesProjection {
	return &JournalEntriesProjection{}
}

func (p *JournalEntriesProjection) Name() string {
	return "ledger.journal_entries"
}

func (p *JournalEntriesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := persistence.FromESEvent(pe)
	if err != nil {
		return fmt.Errorf("journal_entries decode %s: %w", pe.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.JournalEntryPosted:
		_, err := tx.Exec(ctx, `
			INSERT INTO ledger.journal_entries (
				entry_id, transfer_id, source_account_id, destination_account_id,
				amount_minor, currency, provider_reference, status, version, posted_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,'posted',$8,$9,$9)
			ON CONFLICT (entry_id) DO NOTHING
		`,
			ev.EntryID.String(), ev.TransferID.String(), ev.SourceAccountID, ev.DestinationAccountID,
			ev.AmountMinor, ev.Currency, ev.ProviderReference, pe.StreamVersion, ev.PostedAt.UTC(),
		)
		return err

	case eventsv1.JournalEntryReversed:
		_, err := tx.Exec(ctx, `
			UPDATE ledger.journal_entries
			SET status = 'reversed', reversal_reason = $2, reversed_at = $3, updated_at = $3, version = $4
			WHERE entry_id = $1 AND version < $4
		`, ev.EntryID.String(), ev.Reason, ev.ReversedAt.UTC(), pe.StreamVersion)
		return err

	default:
		return nil
	}
}
