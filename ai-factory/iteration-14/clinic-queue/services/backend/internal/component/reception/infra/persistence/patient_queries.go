package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/platform/crypto"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// PatientSummaryRow is the decrypted (or redacted when erased) read model for patient_summaries.
type PatientSummaryRow struct {
	PatientID    string
	Erased       bool
	FullName     *string
	DateOfBirth  *string
	ContactPhone *string
	ContactEmail *string
	RegisteredAt time.Time
	ErasedAt     *time.Time
}

// PatientQueries serves read-only queries against reception.patients.
type PatientQueries struct {
	roDB     schemaiso.TxBeginner
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

// NewPatientQueries constructs a PatientQueries reader.
func NewPatientQueries(roDB schemaiso.TxBeginner, env *envelope.Envelope, keyStore *encpostgres.Store) *PatientQueries {
	return &PatientQueries{roDB: roDB, env: env, keyStore: keyStore}
}

// GetPatientSummary loads and decrypts a single patient summary, mapping ErrKeyNotFound to redacted output.
func (q *PatientQueries) GetPatientSummary(ctx context.Context, patientID string) (PatientSummaryRow, error) {
	var out PatientSummaryRow
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		sessions := crypto.NewSessionCache(q.env)
		defer sessions.Close()

		var (
			status                       string
			nameCT, dobCT, phoneCT, emCT []byte
		)
		err := tx.QueryRow(txCtx, `
			SELECT patient_id, status, full_name, date_of_birth, contact_phone, contact_email, registered_at, erased_at
			FROM reception.patients
			WHERE patient_id = $1
		`, patientID).Scan(&out.PatientID, &status, &nameCT, &dobCT, &phoneCT, &emCT, &out.RegisteredAt, &out.ErasedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPatientNotFound
		}
		if err != nil {
			return err
		}
		return q.hydratePatientRow(txCtx, tx, sessions, status, nameCT, dobCT, phoneCT, emCT, &out)
	})
	return out, err
}

// ListPatientSummaries returns a bounded, consistent list of patient summaries.
func (q *PatientQueries) ListPatientSummaries(ctx context.Context, erased *bool, limit, offset int) ([]PatientSummaryRow, int64, error) {
	lim, off, err := pagination.Validate(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	preds := make(sq.And, 0, 1)
	if erased != nil {
		if *erased {
			preds = append(preds, sq.Eq{"status": string(domain.PatientStatusErased)})
		} else {
			preds = append(preds, sq.Eq{"status": string(domain.PatientStatusActive)})
		}
	}

	listSQL, listArgs, err := psql.
		Select("patient_id", "status", "full_name", "date_of_birth", "contact_phone", "contact_email", "registered_at", "erased_at").
		From("reception.patients").
		Where(preds).
		OrderBy("registered_at DESC", "patient_id DESC").
		Limit(lim).
		Offset(off).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build list patients SQL: %w", err)
	}
	countSQL, countArgs, err := psql.
		Select("COUNT(*)").
		From("reception.patients").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build count patients SQL: %w", err)
	}

	var items []PatientSummaryRow
	var total int64
	err = schemaiso.InReadRepeatableTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		if cErr := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&total); cErr != nil {
			return cErr
		}
		rows, qErr := tx.Query(txCtx, listSQL, listArgs...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()

		type rawRow struct {
			row                          PatientSummaryRow
			status                       string
			nameCT, dobCT, phoneCT, emCT []byte
		}
		raws := make([]rawRow, 0)
		for rows.Next() {
			var r rawRow
			if sErr := rows.Scan(&r.row.PatientID, &r.status, &r.nameCT, &r.dobCT, &r.phoneCT, &r.emCT, &r.row.RegisteredAt, &r.row.ErasedAt); sErr != nil {
				return sErr
			}
			raws = append(raws, r)
		}
		if rErr := rows.Err(); rErr != nil {
			return rErr
		}

		sessions := crypto.NewSessionCache(q.env)
		defer sessions.Close()
		items = make([]PatientSummaryRow, 0, len(raws))
		for i := range raws {
			if hErr := q.hydratePatientRow(txCtx, tx, sessions, raws[i].status, raws[i].nameCT, raws[i].dobCT, raws[i].phoneCT, raws[i].emCT, &raws[i].row); hErr != nil {
				return hErr
			}
			items = append(items, raws[i].row)
		}
		return nil
	})
	return items, total, err
}

func (q *PatientQueries) hydratePatientRow(
	ctx context.Context,
	tx pgx.Tx,
	sessions *crypto.SessionCache,
	status string,
	nameCT, dobCT, phoneCT, emailCT []byte,
	out *PatientSummaryRow,
) error {
	if domain.PatientStatus(status) == domain.PatientStatusErased {
		out.Erased = true
		out.FullName = nil
		out.DateOfBirth = nil
		out.ContactPhone = nil
		out.ContactEmail = nil
		return nil
	}
	key, err := q.keyStore.GetActiveKey(ctx, tx, PatientKeyScope, out.PatientID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		out.Erased = true
		return nil
	}
	if err != nil {
		return err
	}
	sess, err := sessions.Open(ctx, key)
	if err != nil {
		return err
	}
	aad, err := messaging.BuildAAD(out.PatientID, "Patient", "reception")
	if err != nil {
		return err
	}
	if len(nameCT) > 0 {
		pt, dErr := sess.Decrypt(nameCT, aad)
		if dErr != nil {
			return dErr
		}
		s := string(pt)
		out.FullName = &s
	}
	if len(dobCT) > 0 {
		pt, dErr := sess.Decrypt(dobCT, aad)
		if dErr != nil {
			return dErr
		}
		s := string(pt)
		out.DateOfBirth = &s
	}
	if len(phoneCT) > 0 {
		pt, dErr := sess.Decrypt(phoneCT, aad)
		if dErr != nil {
			return dErr
		}
		s := string(pt)
		out.ContactPhone = &s
	}
	if len(emailCT) > 0 {
		pt, dErr := sess.Decrypt(emailCT, aad)
		if dErr != nil {
			return dErr
		}
		s := string(pt)
		out.ContactEmail = &s
	}
	return nil
}
