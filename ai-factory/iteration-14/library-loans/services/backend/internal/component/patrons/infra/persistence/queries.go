package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// QueryStore serves read-only patron profile queries over the inline patron_profiles projection.
type QueryStore struct {
	roDB   schemaiso.TxBeginner
	crypto *Crypto
}

// NewQueryStore returns a read-only patron QueryStore.
func NewQueryStore(roDB schemaiso.TxBeginner, crypto *Crypto) *QueryStore {
	return &QueryStore{roDB: roDB, crypto: crypto}
}

// ErrNotFound indicates a requested patron profile does not exist.
var ErrNotFound = errors.New("patron profile not found")

type encryptedProfileRow struct {
	row     PatronProfileRow
	emailCT []byte
	phoneCT []byte
	addrCT  []byte
}

// GetPatron loads and decrypts a single patron profile (returning empty contacts when erased).
func (q *QueryStore) GetPatron(ctx context.Context, patronID string) (PatronProfileRow, error) {
	var row PatronProfileRow
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var emailCT, phoneCT, addrCT []byte
		scanErr := tx.QueryRow(txCtx, `
			SELECT patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
			       status, suspension_reason, last_override_reason, last_overridden_by, last_overridden_at,
			       registered_at, updated_at, version
			FROM patrons.patron_profiles
			WHERE patron_id = $1
		`, patronID).Scan(
			&row.PatronID, &row.FullName, &emailCT, &phoneCT, &addrCT,
			&row.Status, &row.SuspensionReason, &row.LastOverrideReason, &row.LastOverriddenBy, &row.LastOverriddenAt,
			&row.RegisteredAt, &row.UpdatedAt, &row.Version,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if scanErr != nil {
			return scanErr
		}
		if row.Status == "erased" {
			return nil
		}
		sessions := newSessionCache(q.crypto.Envelope)
		defer sessions.close()
		email, phone, addr, decErr := q.crypto.decryptFields(txCtx, tx, sessions, row.PatronID, emailCT, phoneCT, addrCT)
		if decErr != nil {
			return decErr
		}
		row.Email = email
		row.Phone = phone
		row.Address = addr
		return nil
	})
	return row, err
}

// ListPatrons returns a bounded page of patron profiles along with the total count.
// All rows are drained and dbRows closed BEFORE issuing DEK lookup queries on the same pgx.Tx
// to avoid pgx "conn busy" errors when decrypting active patron rows.
func (q *QueryStore) ListPatrons(ctx context.Context, limit, offset int) ([]PatronProfileRow, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var rows []PatronProfileRow
	var total int
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(txCtx, `SELECT COUNT(*) FROM patrons.patron_profiles`).Scan(&total); err != nil {
			return err
		}
		dbRows, err := tx.Query(txCtx, `
			SELECT patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
			       status, suspension_reason, last_override_reason, last_overridden_by, last_overridden_at,
			       registered_at, updated_at, version
			FROM patrons.patron_profiles
			ORDER BY registered_at DESC, patron_id ASC
			LIMIT $1 OFFSET $2
		`, limit, offset)
		if err != nil {
			return err
		}

		var raw []encryptedProfileRow
		for dbRows.Next() {
			var item encryptedProfileRow
			if scanErr := dbRows.Scan(
				&item.row.PatronID, &item.row.FullName, &item.emailCT, &item.phoneCT, &item.addrCT,
				&item.row.Status, &item.row.SuspensionReason, &item.row.LastOverrideReason, &item.row.LastOverriddenBy, &item.row.LastOverriddenAt,
				&item.row.RegisteredAt, &item.row.UpdatedAt, &item.row.Version,
			); scanErr != nil {
				dbRows.Close()
				return scanErr
			}
			raw = append(raw, item)
		}
		if err := dbRows.Err(); err != nil {
			dbRows.Close()
			return err
		}
		dbRows.Close()

		sessions := newSessionCache(q.crypto.Envelope)
		defer sessions.close()

		rows = make([]PatronProfileRow, 0, len(raw))
		for _, item := range raw {
			r := item.row
			if r.Status != "erased" {
				email, phone, addr, decErr := q.crypto.decryptFields(txCtx, tx, sessions, r.PatronID, item.emailCT, item.phoneCT, item.addrCT)
				if decErr != nil {
					return decErr
				}
				r.Email = email
				r.Phone = phone
				r.Address = addr
			}
			rows = append(rows, r)
		}
		return nil
	})
	return rows, total, err
}
