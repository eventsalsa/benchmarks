package cqrs

import (
	"context"
	"errors"
	"time"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	"github.com/clinic-queue/backend/internal/component/reception/public"
	"github.com/clinic-queue/backend/internal/component/reception/public/queries"
)

// RegisterPatientQueries mounts reception read handlers on query.Bus.
func RegisterPatientQueries(bus *query.Bus, pool *pgxpool.Pool, crypto *persistence.CryptoDeps) error {
	if err := query.Register(bus, query.Func[queries.GetPatientV1, queries.PatientDTO](func(ctx context.Context, q queries.GetPatientV1) (queries.PatientDTO, error) {
		var dto queries.PatientDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var pidStr string
			var fullNameEnc, emailEnc, phoneEnc, dobEnc []byte
			var erasedAt *time.Time
			err := tx.QueryRow(ctx, `
				SELECT patient_id, full_name_enc, email_enc, phone_enc, date_of_birth_enc,
					erased, registered_at, erased_at
				FROM reception.patient_directory
				WHERE patient_id = $1
			`, q.PatientID.String()).Scan(
				&pidStr, &fullNameEnc, &emailEnc, &phoneEnc, &dobEnc,
				&dto.Erased, &dto.RegisteredAt, &erasedAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrPatientNotFound
			}
			if err != nil {
				return err
			}
			dto.PatientID = uuid.MustParse(pidStr)
			dto.ErasedAt = erasedAt
			if !dto.Erased {
				sc := crypto.NewSessionCache(tx)
				defer sc.Close()
				fn, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "pd.full_name", fullNameEnc)
				if err != nil {
					return err
				}
				em, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "pd.email", emailEnc)
				if err != nil {
					return err
				}
				ph, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "pd.phone", phoneEnc)
				if err != nil {
					return err
				}
				dob, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "pd.dob", dobEnc)
				if err != nil {
					return err
				}
				dto.FullName = string(fn)
				dto.Email = string(em)
				dto.Phone = string(ph)
				dto.DateOfBirth = string(dob)
			}
			return nil
		})
		return dto, err
	})); err != nil {
		return err
	}

	if err := query.Register(bus, query.Func[queries.GetQueueEntryV1, queries.QueueEntryDTO](func(ctx context.Context, q queries.GetQueueEntryV1) (queries.QueueEntryDTO, error) {
		var dto queries.QueueEntryDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var eidStr, pidStr string
			var triageEnc []byte
			err := tx.QueryRow(ctx, `
				SELECT entry_id, patient_id, queue_number, triage_reason_enc, priority,
					status, room, consultation_id, cancel_reason, checked_in_at, called_at, completed_at
				FROM reception.queue_board
				WHERE entry_id = $1
			`, q.EntryID.String()).Scan(
				&eidStr, &pidStr, &dto.QueueNumber, &triageEnc, &dto.Priority,
				&dto.Status, &dto.Room, &dto.ConsultationID, &dto.CancelReason,
				&dto.CheckedInAt, &dto.CalledAt, &dto.CompletedAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrEntryNotFound
			}
			if err != nil {
				return err
			}
			dto.EntryID = uuid.MustParse(eidStr)
			dto.PatientID = uuid.MustParse(pidStr)
			sc := crypto.NewSessionCache(tx)
			defer sc.Close()
			tr, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "qb.triage_reason", triageEnc)
			if err != nil {
				return err
			}
			dto.TriageReason = string(tr)
			return nil
		})
		return dto, err
	})); err != nil {
		return err
	}

	if err := query.Register(bus, query.Func[queries.ListQueueV1, []queries.QueueEntryDTO](func(ctx context.Context, _ queries.ListQueueV1) ([]queries.QueueEntryDTO, error) {
		var out []queries.QueueEntryDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT entry_id, patient_id, queue_number, triage_reason_enc, priority,
					status, room, consultation_id, cancel_reason, checked_in_at, called_at, completed_at
				FROM reception.queue_board
				ORDER BY checked_in_at ASC
			`)
			if err != nil {
				return err
			}
			type rawRow struct {
				dto       queries.QueueEntryDTO
				pidStr    string
				triageEnc []byte
			}
			var rawRows []rawRow
			for rows.Next() {
				var r rawRow
				var eidStr string
				if err := rows.Scan(
					&eidStr, &r.pidStr, &r.dto.QueueNumber, &r.triageEnc, &r.dto.Priority,
					&r.dto.Status, &r.dto.Room, &r.dto.ConsultationID, &r.dto.CancelReason,
					&r.dto.CheckedInAt, &r.dto.CalledAt, &r.dto.CompletedAt,
				); err != nil {
					rows.Close()
					return err
				}
				r.dto.EntryID = uuid.MustParse(eidStr)
				r.dto.PatientID = uuid.MustParse(r.pidStr)
				rawRows = append(rawRows, r)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}

			sc := crypto.NewSessionCache(tx)
			defer sc.Close()
			for _, r := range rawRows {
				tr, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, r.pidStr, "qb.triage_reason", r.triageEnc)
				if err != nil {
					return err
				}
				r.dto.TriageReason = string(tr)
				out = append(out, r.dto)
			}
			return nil
		})
		return out, err
	})); err != nil {
		return err
	}

	if err := query.Register(bus, query.Func[queries.GetKioskCredentialV1, queries.KioskCredentialDTO](func(ctx context.Context, q queries.GetKioskCredentialV1) (queries.KioskCredentialDTO, error) {
		var dto queries.KioskCredentialDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var kidStr string
			var kv int
			err := tx.QueryRow(ctx, `
				SELECT credential_id, kiosk_label, key_version, revoked, revoke_reason,
					issued_at, rotated_at, revoked_at
				FROM reception.kiosk_credentials
				WHERE credential_id = $1
			`, q.CredentialID.String()).Scan(
				&kidStr, &dto.KioskLabel, &kv, &dto.Revoked, &dto.RevokeReason,
				&dto.IssuedAt, &dto.RotatedAt, &dto.RevokedAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrCredentialNotFound
			}
			if err != nil {
				return err
			}
			dto.CredentialID = uuid.MustParse(kidStr)
			dto.KeyVersion = int64(kv)
			return nil
		})
		return dto, err
	})); err != nil {
		return err
	}

	return query.Register(bus, query.Func[queries.VerifyKioskTokenV1, bool](func(ctx context.Context, q queries.VerifyKioskTokenV1) (bool, error) {
		var active bool
		bidx := crypto.Hasher.Hash(q.Secret)
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			err := tx.QueryRow(ctx, `
				SELECT NOT revoked
				FROM reception.kiosk_credentials
				WHERE token_bidx = $1
			`, bidx).Scan(&active)
			if errors.Is(err, pgx.ErrNoRows) {
				active = false
				return nil
			}
			return err
		})
		return active, err
	}))
}
