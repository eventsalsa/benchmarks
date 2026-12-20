package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
)

// CatalogProjection maintains lending.catalog_copies inline with LoanCopy mutations.
type CatalogProjection struct{}

// NewCatalogProjection constructs the inline catalog_copies projection.
func NewCatalogProjection() *CatalogProjection {
	return &CatalogProjection{}
}

// Apply upserts the catalog_copies row for the committed aggregate state inside tx.
func (p *CatalogProjection) Apply(ctx context.Context, tx pgx.Tx, state domain.LoanCopy, events []domain.Event) error {
	if len(events) == 0 {
		return nil
	}
	updatedAt, err := state.UpdatedAtTime()
	if err != nil {
		return fmt.Errorf("parse updated_at for %q: %w", state.CopyID, err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO lending.catalog_copies (
			copy_id, isbn, title, status, active_loan_id, borrower_id,
			last_return_condition, quarantine_reason, cataloged_by, version, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9,
			(SELECT version FROM lending.loan_copies WHERE copy_id = $1),
			$10
		)
		ON CONFLICT (copy_id) DO UPDATE SET
			isbn = EXCLUDED.isbn,
			title = EXCLUDED.title,
			status = EXCLUDED.status,
			active_loan_id = EXCLUDED.active_loan_id,
			borrower_id = EXCLUDED.borrower_id,
			last_return_condition = EXCLUDED.last_return_condition,
			quarantine_reason = EXCLUDED.quarantine_reason,
			cataloged_by = EXCLUDED.cataloged_by,
			version = EXCLUDED.version,
			updated_at = EXCLUDED.updated_at
	`,
		state.CopyID,
		state.ISBN,
		state.Title,
		string(state.Status),
		nullableText(state.ActiveLoanID),
		nullableText(state.BorrowerID),
		nullableText(state.LastReturnCondition),
		nullableText(state.QuarantineReason),
		state.CatalogedBy,
		updatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert catalog_copies %q: %w", state.CopyID, err)
	}
	return nil
}

func nullableText(value string) any {
	if value == "" {
		return nil
	}
	return value
}
