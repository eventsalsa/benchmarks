package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
)

// CopyEventEffect runs inside the aggregate transaction for a newly emitted copy event.
type CopyEventEffect interface {
	ApplyCopyEvent(ctx context.Context, tx pgx.Tx, eventID string, event domain.CopyEvent) error
}
