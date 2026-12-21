package persistence

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	persist "eventsalsa.dev/cqrs/persistence"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

// PatronAccountRepository implements persistence.StateRepository[domain.PatronAccountState]
// over an explicit pgx.Tx with optimistic concurrency control.
type PatronAccountRepository struct {
	tx pgx.Tx
}

var _ persist.StateRepository[domain.PatronAccountState] = (*PatronAccountRepository)(nil)

// NewPatronAccountRepository binds the PatronAccount repository to an explicit transaction.
func NewPatronAccountRepository(tx pgx.Tx) *PatronAccountRepository {
	return &PatronAccountRepository{tx: tx}
}

// Load reads the current PatronAccount aggregate state and its version.
func (r *PatronAccountRepository) Load(ctx context.Context, id string) (domain.PatronAccountState, int64, error) {
	if !validUUID(id) {
		return domain.PatronAccountState{}, 0, persist.ErrNotFound
	}
	var (
		version       int64
		balanceCents  int64
		assessedBytes []byte
	)
	err := r.tx.QueryRow(ctx, `
		SELECT version, balance_cents, assessed_loans
		FROM patron_accounts
		WHERE id = $1::uuid`,
		id,
	).Scan(&version, &balanceCents, &assessedBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PatronAccountState{}, 0, persist.ErrNotFound
	}
	if err != nil {
		return domain.PatronAccountState{}, 0, err
	}
	assessed := map[string]int64{}
	if len(assessedBytes) > 0 {
		if unmarshalErr := json.Unmarshal(assessedBytes, &assessed); unmarshalErr != nil {
			return domain.PatronAccountState{}, 0, unmarshalErr
		}
	}
	return domain.PatronAccountState{
		ID:            id,
		BalanceCents:  balanceCents,
		AssessedLoans: assessed,
	}, version, nil
}

// Save inserts (expectedVersion == 0) or updates guarded by WHERE version = $N.
func (r *PatronAccountRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.PatronAccountState) error {
	assessed := state.AssessedLoans
	if assessed == nil {
		assessed = map[string]int64{}
	}
	assessedJSON, err := json.Marshal(assessed)
	if err != nil {
		return err
	}
	nextVersion := expectedVersion + 1
	if expectedVersion == 0 {
		_, err = r.tx.Exec(ctx, `
			INSERT INTO patron_accounts (id, version, balance_cents, assessed_loans)
			VALUES ($1::uuid, $2, $3, $4::jsonb)`,
			id, nextVersion, state.BalanceCents, string(assessedJSON),
		)
		if err != nil {
			if isUniqueViolation(err) {
				return persist.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE patron_accounts
		SET version = $2, balance_cents = $3, assessed_loans = $4::jsonb
		WHERE id = $1::uuid AND version = $5`,
		id, nextVersion, state.BalanceCents, string(assessedJSON), expectedVersion,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return persist.ErrConcurrencyConflict
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return persist.ErrConcurrencyConflict
	}
	return nil
}
