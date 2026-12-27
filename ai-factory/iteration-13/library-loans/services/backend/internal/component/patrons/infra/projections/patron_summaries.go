// Package projections implements inline read-model updaters for patrons.
package projections

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
)

// PatronSummaryProjector maintains patrons.patron_summaries inline within write transactions.
type PatronSummaryProjector struct{}

// Upsert writes or updates the patron summary row using ciphertext contact columns only.
func (PatronSummaryProjector) Upsert(
	ctx context.Context,
	tx pgx.Tx,
	p domain.Patron,
	emailEnc, phoneEnc, addressEnc, emailBidx *string,
	version int64,
) error {
	if p.Status == domain.StatusErased {
		emailEnc, phoneEnc, addressEnc, emailBidx = nil, nil, nil, nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO patrons.patron_summaries (
			patron_id, membership_number, full_name, email_enc, phone_enc, address_enc,
			email_bidx, status, suspension_reason, registered_at, updated_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (patron_id) DO UPDATE SET
			membership_number = EXCLUDED.membership_number,
			full_name         = EXCLUDED.full_name,
			email_enc         = EXCLUDED.email_enc,
			phone_enc         = EXCLUDED.phone_enc,
			address_enc       = EXCLUDED.address_enc,
			email_bidx        = EXCLUDED.email_bidx,
			status            = EXCLUDED.status,
			suspension_reason = EXCLUDED.suspension_reason,
			updated_at        = EXCLUDED.updated_at,
			version           = EXCLUDED.version
	`, p.PatronID, p.MembershipNumber, p.FullName, emailEnc, phoneEnc, addressEnc,
		emailBidx, p.Status, p.SuspensionReason, p.RegisteredAt, p.UpdatedAt, version)
	return err
}
