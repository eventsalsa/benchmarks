package cqrs

import (
	"context"
	"errors"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	compliancepublic "example.com/treasury-ledger/internal/component/compliance/public"
	queries "example.com/treasury-ledger/internal/component/compliance/public/queries/v1"
)

// GetComplianceReviewHandler reads compliance review projections.
type GetComplianceReviewHandler struct {
	pool *pgxpool.Pool
}

// Handle implements query.Handler.
func (h *GetComplianceReviewHandler) Handle(ctx context.Context, q queries.GetComplianceReview) (queries.ComplianceReview, error) {
	var out queries.ComplianceReview
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var (
			reason     pgtype.Text
			reviewerID pgtype.Text
			decidedAt  pgtype.Timestamptz
			settledAt  time.Time
			requested  time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT transfer_id, customer_id, amount_minor, currency, threshold_minor, status,
			       reason, reviewer_id, settled_at, requested_at, decided_at
			FROM compliance.compliance_reviews
			WHERE transfer_id = $1
		`, q.TransferID).Scan(
			&out.TransferID, &out.CustomerID, &out.AmountMinor, &out.Currency, &out.ThresholdMinor, &out.Status,
			&reason, &reviewerID, &settledAt, &requested, &decidedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return compliancepublic.ErrReviewNotFound
		}
		if err != nil {
			return err
		}
		out.SettledAt = settledAt
		out.RequestedAt = requested
		if reason.Valid {
			value := reason.String
			out.Reason = &value
		}
		if reviewerID.Valid {
			value := reviewerID.String
			out.ReviewerID = &value
		}
		if decidedAt.Valid {
			value := decidedAt.Time
			out.DecidedAt = &value
		}
		return nil
	})
	if err != nil {
		return queries.ComplianceReview{}, MapError(err)
	}
	return out, nil
}
