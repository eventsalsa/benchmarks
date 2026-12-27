// Package projections implements inline read-model projections for ledger.
package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/shared/money"
)

// AccountSummariesProjection maintains ledger.account_summaries inline inside
// the write transaction, including the unique HMAC blind index.
type AccountSummariesProjection struct {
	codec  *persistence.EventCodec
	hasher *hash.HMACHasher
}

var _ cqrspostgres.Projection = (*AccountSummariesProjection)(nil)

// NewAccountSummariesProjection constructs an AccountSummariesProjection.
func NewAccountSummariesProjection(codec *persistence.EventCodec, hasher *hash.HMACHasher) (*AccountSummariesProjection, error) {
	if codec == nil || hasher == nil {
		return nil, fmt.Errorf("account_summaries projection: codec and hasher must not be nil")
	}
	return &AccountSummariesProjection{codec: codec, hasher: hasher}, nil
}

// Name returns the projection name.
func (*AccountSummariesProjection) Name() string { return "account_summaries" }

// Handle applies a single persisted event to ledger.account_summaries.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection signature
func (p *AccountSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode event %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}

	switch ev := decoded[0].(type) {
	case eventsv1.AccountOpened:
		bidx := persistence.AccountBlindIndex(p.hasher, ev.RoutingNumber, ev.AccountNumber, ev.Currency)
		_, err = tx.Exec(ctx, `
			INSERT INTO ledger.account_summaries (
				account_id, owner_name, account_number_last4, routing_number_last4,
				account_number_bidx, account_type, currency, allow_overdraft,
				status, version, opened_at, updated_at
			) VALUES (
				$1, $2, $3, $4,
				$5, $6, $7, $8,
				'active', $9, $10, $10
			)
		`,
			ev.AccountID, ev.OwnerName, money.MaskLast4(ev.AccountNumber), money.MaskLast4(ev.RoutingNumber),
			bidx, ev.AccountType, ev.Currency, ev.AllowOverdraft,
			pe.StreamVersion, ev.OpenedAt,
		)
	case eventsv1.AccountFrozen:
		_, err = tx.Exec(ctx, `
			UPDATE ledger.account_summaries
			SET status = 'frozen',
			    freeze_reason = $2,
			    version = $3,
			    updated_at = $4
			WHERE account_id = $1 AND version < $3
		`, ev.AccountID, ev.Reason, pe.StreamVersion, ev.FrozenAt)
	case eventsv1.AccountClosed:
		_, err = tx.Exec(ctx, `
			UPDATE ledger.account_summaries
			SET status = 'closed',
			    version = $2,
			    updated_at = $3
			WHERE account_id = $1 AND version < $2
		`, ev.AccountID, pe.StreamVersion, ev.ClosedAt)
	}
	return err
}
