package projections

import (
	"context"
	"fmt"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// NewAccountBalancesProjection updates ledger.account_balances atomically inside the JournalEntry
// write transaction, guarded by ledger.account_balance_entries for idempotency.
func NewAccountBalancesProjection() cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		decoded, err := persistence.FromESEvent(pe)
		if err != nil {
			return fmt.Errorf("account_balances decode %s: %w", pe.EventType, err)
		}

		switch ev := decoded.(type) {
		case eventsv1.JournalEntryPosted:
			tag, err := tx.Exec(ctx, `
				INSERT INTO ledger.account_balance_entries (entry_id, event_type, applied_at)
				VALUES ($1, 'posted', $2)
				ON CONFLICT (entry_id, event_type) DO NOTHING
			`, ev.EntryID.String(), ev.PostedAt.UTC())
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
			if err := applyBalanceDelta(ctx, tx, ev.SourceAccountID, ev.Currency, ev.AmountMinor, 0, ev.PostedAt.UTC()); err != nil {
				return err
			}
			return applyBalanceDelta(ctx, tx, ev.DestinationAccountID, ev.Currency, 0, ev.AmountMinor, ev.PostedAt.UTC())

		case eventsv1.JournalEntryReversed:
			tag, err := tx.Exec(ctx, `
				INSERT INTO ledger.account_balance_entries (entry_id, event_type, applied_at)
				VALUES ($1, 'reversed', $2)
				ON CONFLICT (entry_id, event_type) DO NOTHING
			`, ev.EntryID.String(), ev.ReversedAt.UTC())
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
			// Compensating reversal: credit source back, debit destination back.
			if err := applyBalanceDelta(ctx, tx, ev.SourceAccountID, ev.Currency, 0, ev.AmountMinor, ev.ReversedAt.UTC()); err != nil {
				return err
			}
			return applyBalanceDelta(ctx, tx, ev.DestinationAccountID, ev.Currency, ev.AmountMinor, 0, ev.ReversedAt.UTC())

		default:
			return nil
		}
	})
}

func applyBalanceDelta(ctx context.Context, tx pgx.Tx, accountID, currency string, debitDelta, creditDelta int64, at time.Time) error {
	netDelta := creditDelta - debitDelta
	_, err := tx.Exec(ctx, `
		INSERT INTO ledger.account_balances (
			account_id, currency, total_debited_minor, total_credited_minor, net_balance_minor, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (account_id, currency) DO UPDATE SET
			total_debited_minor  = ledger.account_balances.total_debited_minor  + EXCLUDED.total_debited_minor,
			total_credited_minor = ledger.account_balances.total_credited_minor + EXCLUDED.total_credited_minor,
			net_balance_minor    = ledger.account_balances.net_balance_minor    + EXCLUDED.net_balance_minor,
			updated_at           = GREATEST(ledger.account_balances.updated_at, EXCLUDED.updated_at)
	`, accountID, currency, debitDelta, creditDelta, netDelta, at)
	return err
}
