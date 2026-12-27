package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// AccountBalancesProjection maintains ledger.account_balances inline inside
// the write transaction on AccountOpened and JournalEntryPosted.
type AccountBalancesProjection struct {
	codec *persistence.EventCodec
}

var _ cqrspostgres.Projection = (*AccountBalancesProjection)(nil)

// NewAccountBalancesProjection constructs an AccountBalancesProjection.
func NewAccountBalancesProjection(codec *persistence.EventCodec) (*AccountBalancesProjection, error) {
	if codec == nil {
		return nil, fmt.Errorf("account_balances projection: codec must not be nil")
	}
	return &AccountBalancesProjection{codec: codec}, nil
}

// Name returns the projection name.
func (*AccountBalancesProjection) Name() string { return "account_balances" }

// Handle applies AccountOpened and JournalEntryPosted to ledger.account_balances.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection signature
func (p *AccountBalancesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode event %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}

	switch ev := decoded[0].(type) {
	case eventsv1.AccountOpened:
		_, err = tx.Exec(ctx, `
			INSERT INTO ledger.account_balances (
				account_id, currency, available_minor, posted_minor, version, updated_at
			) VALUES ($1, $2, 0, 0, 0, $3)
			ON CONFLICT (account_id) DO NOTHING
		`, ev.AccountID, ev.Currency, ev.OpenedAt)
		return err

	case eventsv1.JournalEntryPosted:
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET available_minor = available_minor - $2,
			    posted_minor = posted_minor - $2,
			    version = version + 1,
			    updated_at = $3
			WHERE account_id = $1
		`, ev.DebitAccountID, ev.AmountMinor, ev.PostedAt); err != nil {
			return fmt.Errorf("debit account balance %s: %w", ev.DebitAccountID, err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET available_minor = available_minor + $2,
			    posted_minor = posted_minor + $2,
			    version = version + 1,
			    updated_at = $3
			WHERE account_id = $1
		`, ev.CreditAccountID, ev.AmountMinor, ev.PostedAt); err != nil {
			return fmt.Errorf("credit account balance %s: %w", ev.CreditAccountID, err)
		}

	case eventsv1.ReversalJournalEntryPosted:
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET available_minor = available_minor - $2,
			    posted_minor = posted_minor - $2,
			    version = version + 1,
			    updated_at = $3
			WHERE account_id = $1
		`, ev.DebitAccountID, ev.AmountMinor, ev.PostedAt); err != nil {
			return fmt.Errorf("reversal debit account balance %s: %w", ev.DebitAccountID, err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET available_minor = available_minor + $2,
			    posted_minor = posted_minor + $2,
			    version = version + 1,
			    updated_at = $3
			WHERE account_id = $1
		`, ev.CreditAccountID, ev.AmountMinor, ev.PostedAt); err != nil {
			return fmt.Errorf("reversal credit account balance %s: %w", ev.CreditAccountID, err)
		}
	}
	return nil
}
