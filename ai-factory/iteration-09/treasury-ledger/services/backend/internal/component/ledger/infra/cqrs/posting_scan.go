package cqrs

import (
	"errors"

	"github.com/jackc/pgx/v5"

	ledgerpublic "example.com/treasury-ledger/internal/component/ledger/public"
	queries "example.com/treasury-ledger/internal/component/ledger/public/queries/v1"
)

// scanLedgerPosting maps a missing posting row to the public not-found refusal (rule 14).
func scanLedgerPosting(row pgx.Row) (queries.LedgerPosting, error) {
	var out queries.LedgerPosting
	err := row.Scan(
		&out.TransferID, &out.DebitAccountID, &out.CreditAccountID,
		&out.AmountMinor, &out.Currency, &out.SettledAt, &out.PostedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return queries.LedgerPosting{}, ledgerpublic.ErrPostingNotFound
	}
	if err != nil {
		return queries.LedgerPosting{}, err
	}
	return out, nil
}
