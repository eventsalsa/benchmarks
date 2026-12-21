package persistence

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
)

// StateLoader reconstructs Payout aggregate state for reactors outside the command bus.
type StateLoader struct {
	db     cqrspostgres.TxBeginner
	reader store.StreamReader
}

// NewStateLoader constructs a Payout state loader.
func NewStateLoader(db cqrspostgres.TxBeginner, reader store.StreamReader) *StateLoader {
	return &StateLoader{db: db, reader: reader}
}

// Load folds the full Payout stream inside a short read-only transaction.
func (l *StateLoader) Load(ctx context.Context, payoutID string) (domain.Payout, error) {
	var state domain.Payout
	err := cqrspostgres.InReadTx(ctx, l.db, func(txCtx context.Context, tx pgx.Tx) error {
		stream, readErr := l.reader.ReadStream(txCtx, tx, StreamType, payoutID, nil, nil)
		if readErr != nil {
			return readErr
		}
		state = domain.Initial(payoutID)
		for i := range stream.Events {
			event, decodeErr := DecodeEvent(stream.Events[i])
			if decodeErr != nil {
				return fmt.Errorf("decode %s: %w", stream.Events[i].EventType, decodeErr)
			}
			state = domain.Evolve(state, event)
		}
		return nil
	})
	if err != nil {
		return domain.Payout{}, err
	}
	return state, nil
}
