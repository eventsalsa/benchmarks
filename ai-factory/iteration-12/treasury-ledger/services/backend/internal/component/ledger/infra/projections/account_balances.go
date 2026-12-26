package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// AccountBalancesProjection updates ledger.account_balances inline inside the
// aggregate write transaction. It stores only the masked last-4 account hint.
type AccountBalancesProjection struct {
	codec *persistence.EventCodec
}

// NewAccountBalancesProjection creates a new inline AccountBalancesProjection.
func NewAccountBalancesProjection(codec *persistence.EventCodec) *AccountBalancesProjection {
	return &AccountBalancesProjection{codec: codec}
}

// Name returns the projection name matching specs/ledger/ledger.choreo.
func (p *AccountBalancesProjection) Name() string {
	return "account_balances"
}

// Handle decodes the persisted event and updates account_balances atomically.
func (p *AccountBalancesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	dep, closeDeps := p.codec.NewDeps(tx)
	defer closeDeps()

	ev, err := p.codec.Codec().Decode(ctx, dep, pe)
	if err != nil {
		return fmt.Errorf("account_balances decode %s: %w", pe.EventType, err)
	}

	switch e := ev.(type) {
	case eventsv1.AccountOpened:
		_, err = tx.Exec(ctx, `
			INSERT INTO ledger.account_balances (
				account_id, owner_name, currency, account_last4,
				balance_cents, opened_at, updated_at, version
			) VALUES ($1,$2,$3,$4,0,$5,$5,$6)
			ON CONFLICT (account_id) DO NOTHING`,
			e.AccountID, e.OwnerName, e.Currency, shared.MaskAccountNumber(e.AccountNumber),
			e.OpenedAt.UTC(), pe.StreamVersion,
		)
		if err != nil {
			return fmt.Errorf("account_balances insert %s: %w", e.AccountID, err)
		}

	case eventsv1.JournalEntryPosted:
		var srcCurrency, dstCurrency string
		if err := tx.QueryRow(ctx, `SELECT currency FROM ledger.account_balances WHERE account_id = $1 FOR UPDATE`, e.SourceAccountID).Scan(&srcCurrency); err != nil {
			return fmt.Errorf("source account %s: %w", e.SourceAccountID, domain.ErrAccountNotFound)
		}
		if err := tx.QueryRow(ctx, `SELECT currency FROM ledger.account_balances WHERE account_id = $1 FOR UPDATE`, e.DestinationAccountID).Scan(&dstCurrency); err != nil {
			return fmt.Errorf("destination account %s: %w", e.DestinationAccountID, domain.ErrAccountNotFound)
		}
		if srcCurrency != e.Currency || dstCurrency != e.Currency {
			return domain.ErrCurrencyMismatch
		}

		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET balance_cents = balance_cents - $2,
			    updated_at = $3
			WHERE account_id = $1`,
			e.SourceAccountID, e.AmountCents, e.PostedAt.UTC(),
		); err != nil {
			return fmt.Errorf("debit source balance %s: %w", e.SourceAccountID, err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET balance_cents = balance_cents + $2,
			    updated_at = $3
			WHERE account_id = $1`,
			e.DestinationAccountID, e.AmountCents, e.PostedAt.UTC(),
		); err != nil {
			return fmt.Errorf("credit destination balance %s: %w", e.DestinationAccountID, err)
		}
	}
	return nil
}
