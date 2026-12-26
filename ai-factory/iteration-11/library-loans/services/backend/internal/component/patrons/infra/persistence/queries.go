package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
)

func (r *PatronRepository) decryptRow(ctx context.Context, tx pgx.Tx, view *public.PatronView, emailEnc, phoneEnc, addrEnc []byte) error {
	if view.Status == string(domain.StatusErased) || (len(emailEnc) == 0 && len(phoneEnc) == 0 && len(addrEnc) == 0) {
		return nil
	}
	encKey, err := r.keyStore.GetActiveKey(ctx, tx, EncryptionScope, view.PatronID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			// Erasable fields redact to empty strings after crypto-shredding.
			return nil
		}
		return err
	}
	sess, err := r.env.OpenSession(ctx, encKey)
	if err != nil {
		return err
	}
	defer sess.Close()

	if view.Email, err = decryptOptional(sess, emailEnc); err != nil {
		return err
	}
	if view.Phone, err = decryptOptional(sess, phoneEnc); err != nil {
		return err
	}
	if view.Address, err = decryptOptional(sess, addrEnc); err != nil {
		return err
	}
	return nil
}

func (r *PatronRepository) GetPatron(ctx context.Context, patronID string) (public.PatronView, error) {
	var view public.PatronView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var emailEnc, phoneEnc, addrEnc []byte
		err := tx.QueryRow(ctx, `
			SELECT patron_id, full_name, status, email_enc, phone_enc, address_enc, suspension_reason, registered_at, updated_at, erased_at
			FROM patrons.patron_directory
			WHERE patron_id = $1
		`, patronID).Scan(
			&view.PatronID, &view.FullName, &view.Status,
			&emailEnc, &phoneEnc, &addrEnc,
			&view.SuspensionReason, &view.RegisteredAt, &view.UpdatedAt, &view.ErasedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrPatronNotFound
			}
			return err
		}
		return r.decryptRow(ctx, tx, &view, emailEnc, phoneEnc, addrEnc)
	})
	return view, err
}

func (r *PatronRepository) ListPatrons(ctx context.Context) ([]public.PatronView, error) {
	var out []public.PatronView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT patron_id, full_name, status, email_enc, phone_enc, address_enc, suspension_reason, registered_at, updated_at, erased_at
			FROM patrons.patron_directory
			ORDER BY registered_at DESC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		type rawRow struct {
			view                        public.PatronView
			emailEnc, phoneEnc, addrEnc []byte
		}
		var raw []rawRow
		for rows.Next() {
			var rr rawRow
			if err := rows.Scan(
				&rr.view.PatronID, &rr.view.FullName, &rr.view.Status,
				&rr.emailEnc, &rr.phoneEnc, &rr.addrEnc,
				&rr.view.SuspensionReason, &rr.view.RegisteredAt, &rr.view.UpdatedAt, &rr.view.ErasedAt,
			); err != nil {
				return err
			}
			raw = append(raw, rr)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		out = make([]public.PatronView, 0, len(raw))
		for i := range raw {
			if err := r.decryptRow(ctx, tx, &raw[i].view, raw[i].emailEnc, raw[i].phoneEnc, raw[i].addrEnc); err != nil {
				return err
			}
			out = append(out, raw[i].view)
		}
		return nil
	})
	return out, err
}
