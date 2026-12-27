package projections

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// AccountBalancesProjection updates ledger.account_balances inline inside the write transaction.
type AccountBalancesProjection struct {
	decoder *persistence.Decoder
}

var _ cqrspostgres.Projection = (*AccountBalancesProjection)(nil)

// NewAccountBalancesProjection constructs an AccountBalancesProjection using the generated upcasting decoder.
func NewAccountBalancesProjection() (*AccountBalancesProjection, error) {
	dec, err := persistence.NewEventDecoder()
	if err != nil {
		return nil, err
	}
	return &AccountBalancesProjection{decoder: dec}, nil
}

// Handle applies AccountOpened, AccountClosed, and JournalEntryPosted (v1 upcasted or v2) idempotently.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection interface.
func (p *AccountBalancesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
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

	switch e := ev.(type) {
	case eventsv1.AccountOpened:
		// Propagate unique constraint violation on code to enforce Rule 2 atomically.
		_, err = tx.Exec(ctx, `
			INSERT INTO ledger.account_balances (
				account_id, code, name, account_type, currency, status,
				debit_total_minor, credit_total_minor, balance_minor,
				version, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				0, 0, 0,
				$7, $8, $8
			)
		`, e.AccountID, e.Code, e.Name, e.AccountType, e.Currency, domain.AccountStatusOpen,
			pe.StreamVersion, e.OpenedAt.UTC())
		return err

	case eventsv1.AccountClosed:
		_, err = tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET status = $2, version = $3, updated_at = $4
			WHERE account_id = $1 AND version < $3
		`, e.AccountID, domain.AccountStatusClosed, pe.StreamVersion, e.ClosedAt.UTC())
		return err

	case eventsv2.JournalEntryPosted:
		ordered := slices.Clone(e.Lines)
		slices.SortFunc(ordered, func(a, b eventsv2.JournalLine) int {
			return strings.Compare(a.AccountID, b.AccountID)
		})
		for _, line := range ordered {
			var acctType string
			var debitTotal, creditTotal int64
			if err := tx.QueryRow(ctx, `
				SELECT account_type, debit_total_minor, credit_total_minor
				FROM ledger.account_balances
				WHERE account_id = $1
				FOR UPDATE
			`, line.AccountID).Scan(&acctType, &debitTotal, &creditTotal); err != nil {
				return fmt.Errorf("lock account %s for balance update: %w", line.AccountID, err)
			}
			if line.Direction == domain.DirectionDebit {
				debitTotal += line.AmountMinor
			} else {
				creditTotal += line.AmountMinor
			}
			newBal := domain.ComputeBalanceMinor(acctType, debitTotal, creditTotal)
			if _, err := tx.Exec(ctx, `
				UPDATE ledger.account_balances
				SET debit_total_minor = $2, credit_total_minor = $3, balance_minor = $4, updated_at = $5
				WHERE account_id = $1
			`, line.AccountID, debitTotal, creditTotal, newBal, e.PostedAt.UTC()); err != nil {
				return fmt.Errorf("update balance for account %s: %w", line.AccountID, err)
			}
		}
		return nil

	default:
		return nil
	}
}
