package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
)

// LateFeeEventEffect runs inside the aggregate transaction for a newly emitted late fee event.
type LateFeeEventEffect interface {
	ApplyLateFeeEvent(ctx context.Context, tx pgx.Tx, eventID string, event domain.LateFeeEvent) error
}
