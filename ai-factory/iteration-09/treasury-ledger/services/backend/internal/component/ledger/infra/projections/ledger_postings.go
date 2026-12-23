package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
	"example.com/treasury-ledger/internal/component/ledger/infra/persistence"
)

// LedgerPostings maintains the inline ledger posting read model.
type LedgerPostings struct {
	codec *persistence.EventCodec
}

// NewLedgerPostings creates the inline ledger posting projection.
func NewLedgerPostings(codec *persistence.EventCodec) *LedgerPostings {
	return &LedgerPostings{codec: codec}
}

// Handle implements cqrspostgres.Projection.
func (p *LedgerPostings) Handle(ctx context.Context, tx pgx.Tx, persisted store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{persisted})
	if err != nil {
		return err
	}
	if len(decoded) != 1 {
		return fmt.Errorf("ledger postings projection expected one event, got %d", len(decoded))
	}
	switch e := decoded[0].(type) {
	case eventsv1.SettlementPosted:
		_, err := tx.Exec(ctx, `
			INSERT INTO ledger.ledger_postings (
				transfer_id, debit_account_id, credit_account_id, amount_minor, currency, settled_at, posted_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (transfer_id) DO NOTHING
		`, e.TransferID, e.DebitAccountID, e.CreditAccountID, e.AmountMinor, e.Currency, e.SettledAt, e.PostedAt)
		return err
	default:
		return nil
	}
}
