package persistence

import (
	"context"
	"errors"
	"time"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type PatronRepository struct {
	tx     pgx.Tx
	crypto *CryptoSuite
}

func NewPatronRepository(tx pgx.Tx, crypto *CryptoSuite) *PatronRepository {
	return &PatronRepository{tx: tx, crypto: crypto}
}

const (
	patronColumns         = `full_name, email_ciphertext, email_key_version, phone_ciphertext, phone_key_version, contact_erased, suspended, suspended_at, suspension_late_fee_count, suspension_cleared_at, registered_at, updated_at, version`
	patronMetadataColumns = `full_name, contact_erased, suspended, suspended_at, suspension_late_fee_count, suspension_cleared_at, registered_at, updated_at, version`
)

type patronRow struct {
	fullName     string
	emailCT      []byte
	phoneCT      []byte
	emailKV      pgtype.Int4
	phoneKV      pgtype.Int4
	erased       bool
	suspended    bool
	suspendedAt  pgtype.Timestamptz
	lateFeeCount pgtype.Int8
	clearedAt    pgtype.Timestamptz
	registeredAt time.Time
	updatedAt    time.Time
	version      int64
}

// Load loads patron state for write commands without decrypting confidential contact fields.
func (r *PatronRepository) Load(ctx context.Context, id string) (domain.PatronState, int64, error) {
	var row patronRow
	err := r.tx.QueryRow(ctx, `SELECT `+patronMetadataColumns+` FROM patrons WHERE patron_id = $1::uuid`, id).
		Scan(&row.fullName, &row.erased, &row.suspended, &row.suspendedAt, &row.lateFeeCount, &row.clearedAt, &row.registeredAt, &row.updatedAt, &row.version)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PatronState{}, 0, cqrspersistence.ErrNotFound
	}
	if err != nil {
		return domain.PatronState{}, 0, err
	}
	return metadataState(id, row), row.version, nil
}

// LoadWithContact loads patron state and decrypts contact fields for authorized read paths.
func (r *PatronRepository) LoadWithContact(ctx context.Context, id string) (domain.PatronState, int64, error) {
	row, err := scanPatronRow(r.tx.QueryRow(ctx, `SELECT `+patronColumns+` FROM patrons WHERE patron_id = $1::uuid`, id))
	if err != nil {
		return domain.PatronState{}, 0, err
	}
	state, err := r.decryptState(ctx, id, row)
	return state, row.version, err
}

func (r *PatronRepository) LoadByEmail(ctx context.Context, email string) (domain.PatronState, int64, error) {
	bidx := r.crypto.EmailBlindIndex(email)
	if bidx == "" {
		return domain.PatronState{}, 0, cqrspersistence.ErrNotFound
	}
	var id string
	row, err := scanPatronRow(
		r.tx.QueryRow(ctx, `SELECT patron_id::text, `+patronColumns+` FROM patrons WHERE email_bidx = $1`, bidx),
		&id,
	)
	if err != nil {
		return domain.PatronState{}, 0, err
	}
	state, err := r.decryptState(ctx, id, row)
	return state, row.version, err
}

func scanPatronRow(row pgx.Row, leading ...any) (patronRow, error) {
	var data patronRow
	dest := append(leading, &data.fullName, &data.emailCT, &data.emailKV, &data.phoneCT, &data.phoneKV, &data.erased, &data.suspended, &data.suspendedAt, &data.lateFeeCount, &data.clearedAt, &data.registeredAt, &data.updatedAt, &data.version)
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return patronRow{}, cqrspersistence.ErrNotFound
		}
		return patronRow{}, err
	}
	return data, nil
}

func metadataState(id string, row patronRow) domain.PatronState {
	state := domain.PatronState{
		ID:            id,
		Registered:    true,
		FullName:      row.fullName,
		ContactErased: row.erased,
		Suspended:     row.suspended,
		RegisteredAt:  row.registeredAt,
		UpdatedAt:     row.updatedAt,
	}
	if row.suspendedAt.Valid {
		state.SuspendedAt = row.suspendedAt.Time
	}
	if row.lateFeeCount.Valid {
		state.SuspensionLateFeeCount = row.lateFeeCount.Int64
	}
	if row.clearedAt.Valid {
		state.SuspensionClearedAt = row.clearedAt.Time
	}
	return state
}

func (r *PatronRepository) decryptState(ctx context.Context, id string, row patronRow) (domain.PatronState, error) {
	state := metadataState(id, row)
	if row.erased || (len(row.emailCT) == 0 && len(row.phoneCT) == 0) {
		return state, nil
	}
	key, err := r.crypto.ActivePatronKey(ctx, r.tx, id)
	if err != nil {
		if IsMissingKeyError(err) {
			return state, nil
		}
		return domain.PatronState{}, err
	}
	email, phone, err := r.crypto.DecryptPatronContact(ctx, key, row.emailCT, row.phoneCT)
	if err != nil {
		if IsMissingKeyError(err) {
			return state, nil
		}
		return domain.PatronState{}, err
	}
	state.Email = email
	state.Phone = phone
	return state, nil
}

func (r *PatronRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.PatronState) error {
	if expectedVersion == 0 {
		key, err := r.crypto.CreatePatronKey(ctx, r.tx, id)
		if err != nil {
			if errors.Is(err, encryption.ErrKeyExists) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return cqrspersistence.ErrConcurrencyConflict
			}
			return mapDBError(err)
		}
		emailCT, phoneCT, err := r.crypto.EncryptPatronContact(ctx, key, state.Email, state.Phone)
		if err != nil {
			return err
		}
		bidx := nullableBlindIndex(r.crypto, state.Email)
		_, err = r.tx.Exec(ctx, `
			INSERT INTO patrons (
				patron_id, full_name, email_ciphertext, email_key_version,
				phone_ciphertext, phone_key_version, email_bidx, contact_erased,
				suspended, suspended_at, suspension_late_fee_count, suspension_cleared_at,
				registered_at, updated_at, version
			) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, 1)`,
			id, state.FullName, emailCT, key.KeyVersion, phoneCT, key.KeyVersion, bidx, state.ContactErased,
			state.Suspended, nullableTime(state.SuspendedAt), nullableCount(state.SuspensionLateFeeCount), nullableTime(state.SuspensionClearedAt),
			state.RegisteredAt, state.UpdatedAt,
		)
		return mapDBError(err)
	}

	if state.ContactErased {
		if err := r.crypto.DestroyPatronKeys(ctx, r.tx, id); err != nil {
			return err
		}
		tag, err := r.tx.Exec(ctx, `
			UPDATE patrons SET
				full_name = $2,
				email_ciphertext = NULL,
				email_key_version = NULL,
				phone_ciphertext = NULL,
				phone_key_version = NULL,
				email_bidx = NULL,
				contact_erased = TRUE,
				suspended = $4,
				suspended_at = $5,
				suspension_late_fee_count = $6,
				suspension_cleared_at = $7,
				updated_at = $3,
				version = version + 1
			WHERE patron_id = $1::uuid AND version = $8`,
			id, state.FullName, state.UpdatedAt, state.Suspended, nullableTime(state.SuspendedAt),
			nullableCount(state.SuspensionLateFeeCount), nullableTime(state.SuspensionClearedAt), expectedVersion,
		)
		if err != nil {
			return mapDBError(err)
		}
		if tag.RowsAffected() == 0 {
			return cqrspersistence.ErrConcurrencyConflict
		}
		return nil
	}

	// Commands that do not change contact are loaded metadata-only; preserve the
	// encrypted contact columns and blind index instead of re-encrypting empty values.
	if state.Email == "" && state.Phone == "" {
		tag, err := r.tx.Exec(ctx, `
			UPDATE patrons SET
				full_name = $2,
				contact_erased = FALSE,
				suspended = $3,
				suspended_at = $4,
				suspension_late_fee_count = $5,
				suspension_cleared_at = $6,
				updated_at = $7,
				version = version + 1
			WHERE patron_id = $1::uuid AND version = $8`,
			id, state.FullName, state.Suspended,
			nullableTime(state.SuspendedAt), nullableCount(state.SuspensionLateFeeCount), nullableTime(state.SuspensionClearedAt),
			state.UpdatedAt, expectedVersion,
		)
		if err != nil {
			return mapDBError(err)
		}
		if tag.RowsAffected() == 0 {
			return cqrspersistence.ErrConcurrencyConflict
		}
		return nil
	}

	key, err := r.crypto.ActivePatronKey(ctx, r.tx, id)
	if err != nil {
		return err
	}
	emailCT, phoneCT, err := r.crypto.EncryptPatronContact(ctx, key, state.Email, state.Phone)
	if err != nil {
		return err
	}
	bidx := nullableBlindIndex(r.crypto, state.Email)
	tag, err := r.tx.Exec(ctx, `
		UPDATE patrons SET
			full_name = $2,
			email_ciphertext = $3,
			email_key_version = $4,
			phone_ciphertext = $5,
			phone_key_version = $6,
			email_bidx = $7,
			contact_erased = FALSE,
			suspended = $8,
			suspended_at = $9,
			suspension_late_fee_count = $10,
			suspension_cleared_at = $11,
			updated_at = $12,
			version = version + 1
		WHERE patron_id = $1::uuid AND version = $13`,
		id, state.FullName, emailCT, key.KeyVersion, phoneCT, key.KeyVersion, bidx, state.Suspended,
		nullableTime(state.SuspendedAt), nullableCount(state.SuspensionLateFeeCount), nullableTime(state.SuspensionClearedAt),
		state.UpdatedAt, expectedVersion,
	)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}

func nullableBlindIndex(crypto *CryptoSuite, email string) any {
	bidx := crypto.EmailBlindIndex(email)
	if bidx == "" {
		return nil
	}
	return bidx
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func nullableCount(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}
