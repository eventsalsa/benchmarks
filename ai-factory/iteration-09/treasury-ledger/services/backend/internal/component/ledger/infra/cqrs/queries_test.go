package cqrs

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	ledgerpublic "example.com/treasury-ledger/internal/component/ledger/public"
)

type failingRow struct {
	err error
}

func (r failingRow) Scan(_ ...any) error {
	return r.err
}

func TestScanLedgerPostingNotFound(t *testing.T) {
	// rule 14: a posting query for a transfer that has no posting returns not found.
	_, err := scanLedgerPosting(failingRow{err: pgx.ErrNoRows})
	if !errors.Is(err, ledgerpublic.ErrPostingNotFound) {
		t.Fatalf("scanLedgerPosting(no rows) error = %v, want ErrPostingNotFound", err)
	}
}
