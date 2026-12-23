package projections

import (
	"context"
	"fmt"
	"sort"
	"time"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
	"example.com/treasury-ledger/internal/component/ledger/infra/persistence"
)

// AccountBalances maintains the inline account balance read model.
type AccountBalances struct {
	codec *persistence.EventCodec
}

// NewAccountBalances creates the inline account balance projection.
func NewAccountBalances(codec *persistence.EventCodec) *AccountBalances {
	return &AccountBalances{codec: codec}
}

// Handle implements cqrspostgres.Projection.
func (p *AccountBalances) Handle(ctx context.Context, tx pgx.Tx, persisted store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{persisted})
	if err != nil {
		return err
	}
	if len(decoded) != 1 {
		return fmt.Errorf("account balances projection expected one event, got %d", len(decoded))
	}
	switch e := decoded[0].(type) {
	case eventsv1.SettlementPosted:
		accounts := sortedAccounts(e.DebitAccountID, e.CreditAccountID)
		if err := lockAccountBalances(ctx, tx, accounts, e.Currency, e.PostedAt); err != nil {
			return err
		}
		for _, accountID := range accounts {
			if err := recomputeAccountBalance(ctx, tx, accountID, e.Currency, e.PostedAt); err != nil {
				return err
			}
		}
		return nil
	default:
		return nil
	}
}

func sortedAccounts(accounts ...string) []string {
	unique := make([]string, 0, len(accounts))
	seen := make(map[string]struct{}, len(accounts))
	for _, account := range accounts {
		if _, ok := seen[account]; ok {
			continue
		}
		seen[account] = struct{}{}
		unique = append(unique, account)
	}
	sort.Strings(unique)
	return unique
}

// lockAccountBalances ensures both affected account rows exist and serializes
// concurrent postings for the same account in a deterministic order before
// recomputing sums from ledger_postings.
func lockAccountBalances(ctx context.Context, tx pgx.Tx, accounts []string, currency string, updatedAt time.Time) error {
	for _, accountID := range accounts {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger.account_balances (
				account_id, currency, debit_total_minor, credit_total_minor, balance_minor, updated_at
			) VALUES ($1, $2, 0, 0, 0, $3)
			ON CONFLICT (account_id, currency) DO NOTHING
		`, accountID, currency, updatedAt); err != nil {
			return err
		}
		var lockedAccount string
		if err := tx.QueryRow(ctx, `
			SELECT account_id
			FROM ledger.account_balances
			WHERE account_id = $1 AND currency = $2
			FOR UPDATE
		`, accountID, currency).Scan(&lockedAccount); err != nil {
			return err
		}
	}
	return nil
}

// recomputeAccountBalance derives the balance from idempotent posting rows so replaying
// the same SettlementPosted event converges on the same totals.
func recomputeAccountBalance(ctx context.Context, tx pgx.Tx, accountID, currency string, updatedAt time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO ledger.account_balances (
			account_id, currency, debit_total_minor, credit_total_minor, balance_minor, updated_at
		)
		SELECT
			$1,
			$2,
			SUM(CASE WHEN debit_account_id = $1 THEN amount_minor ELSE 0 END),
			SUM(CASE WHEN credit_account_id = $1 THEN amount_minor ELSE 0 END),
			SUM(CASE WHEN debit_account_id = $1 THEN amount_minor ELSE 0 END)
				- SUM(CASE WHEN credit_account_id = $1 THEN amount_minor ELSE 0 END),
			$3
		FROM ledger.ledger_postings
		WHERE currency = $2 AND (debit_account_id = $1 OR credit_account_id = $1)
		HAVING COUNT(*) > 0
		ON CONFLICT (account_id, currency) DO UPDATE SET
			debit_total_minor = EXCLUDED.debit_total_minor,
			credit_total_minor = EXCLUDED.credit_total_minor,
			balance_minor = EXCLUDED.balance_minor,
			updated_at = EXCLUDED.updated_at
		WHERE (
			ledger.account_balances.debit_total_minor,
			ledger.account_balances.credit_total_minor,
			ledger.account_balances.balance_minor,
			ledger.account_balances.updated_at
		) IS DISTINCT FROM (
			EXCLUDED.debit_total_minor,
			EXCLUDED.credit_total_minor,
			EXCLUDED.balance_minor,
			EXCLUDED.updated_at
		)
	`, accountID, currency, updatedAt)
	return err
}
