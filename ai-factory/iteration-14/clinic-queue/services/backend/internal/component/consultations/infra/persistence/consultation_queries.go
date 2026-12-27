package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	"github.com/example/clinic-queue/services/backend/internal/platform/crypto"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// ConsultationSummaryRow represents one consultation summary projection row.
type ConsultationSummaryRow struct {
	ConsultationID     string
	QueueEntryID       string
	PatientID          string
	TriagePriority     *string
	Status             string
	CalledBy           string
	ClinicianID        *string
	OutcomeCode        *string
	OutcomeSummary     *string
	ReferralSpecialty  *string
	ReferralNotes      *string
	PersonalDataErased bool
	CalledAt           time.Time
	StartedAt          *time.Time
	CompletedAt        *time.Time
}

// ConsultationNoteRow represents one consultation note projection row.
type ConsultationNoteRow struct {
	NoteID         string
	ConsultationID string
	ClinicianID    string
	NoteText       *string
	Redacted       bool
	RecordedAt     time.Time
}

// ConsultationQueries serves read-only queries against consultations tables.
type ConsultationQueries struct {
	roDB     schemaiso.TxBeginner
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

// NewConsultationQueries constructs a ConsultationQueries reader.
func NewConsultationQueries(roDB schemaiso.TxBeginner, env *envelope.Envelope, keyStore *encpostgres.Store) *ConsultationQueries {
	return &ConsultationQueries{roDB: roDB, env: env, keyStore: keyStore}
}

// GetConsultationSummary returns a single consultation summary with decrypted or redacted PII fields.
func (q *ConsultationQueries) GetConsultationSummary(ctx context.Context, consultationID string) (ConsultationSummaryRow, error) {
	var out ConsultationSummaryRow
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			summaryCT  []byte
			refNotesCT []byte
			erased     bool
		)
		err := tx.QueryRow(txCtx, `
			SELECT c.consultation_id, c.queue_entry_id, c.patient_id, c.triage_priority, c.status, c.called_by,
			       c.clinician_id, c.outcome_code, c.outcome_summary, c.referral_specialty, c.referral_notes,
			       c.called_at, c.started_at, c.completed_at,
			       COALESCE(p.erased, FALSE)
			FROM consultations.consultations c
			LEFT JOIN consultations.patient_privacy_records p ON p.patient_id = c.patient_id
			WHERE c.consultation_id = $1
		`, consultationID).Scan(
			&out.ConsultationID, &out.QueueEntryID, &out.PatientID, &out.TriagePriority, &out.Status, &out.CalledBy,
			&out.ClinicianID, &out.OutcomeCode, &summaryCT, &out.ReferralSpecialty, &refNotesCT,
			&out.CalledAt, &out.StartedAt, &out.CompletedAt,
			&erased,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return err
		}
		out.PersonalDataErased = erased
		sessions := crypto.NewSessionCache(q.env)
		defer sessions.Close()
		return q.hydrateEncryptedFields(txCtx, tx, sessions, summaryCT, refNotesCT, &out)
	})
	return out, err
}

// ListConsultationSummaries returns bounded consultation summaries optionally filtered by patient, queue entry, or status.
func (q *ConsultationQueries) ListConsultationSummaries(
	ctx context.Context,
	patientID, queueEntryID, status *string,
	limit, offset int,
) ([]ConsultationSummaryRow, int64, error) {
	lim, off, err := pagination.Validate(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	preds := make(sq.And, 0, 3)
	if patientID != nil && strings.TrimSpace(*patientID) != "" {
		preds = append(preds, sq.Eq{"c.patient_id": strings.TrimSpace(*patientID)})
	}
	if queueEntryID != nil && strings.TrimSpace(*queueEntryID) != "" {
		preds = append(preds, sq.Eq{"c.queue_entry_id": strings.TrimSpace(*queueEntryID)})
	}
	if status != nil && strings.TrimSpace(*status) != "" {
		preds = append(preds, sq.Eq{"c.status": strings.TrimSpace(*status)})
	}

	listSQL, listArgs, err := psql.
		Select(
			"c.consultation_id", "c.queue_entry_id", "c.patient_id", "c.triage_priority", "c.status", "c.called_by",
			"c.clinician_id", "c.outcome_code", "c.outcome_summary", "c.referral_specialty", "c.referral_notes",
			"c.called_at", "c.started_at", "c.completed_at",
			"COALESCE(p.erased, FALSE)",
		).
		From("consultations.consultations c").
		LeftJoin("consultations.patient_privacy_records p ON p.patient_id = c.patient_id").
		Where(preds).
		OrderBy("c.called_at DESC", "c.consultation_id DESC").
		Limit(lim).
		Offset(off).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build list consultations SQL: %w", err)
	}
	countSQL, countArgs, err := psql.
		Select("COUNT(*)").
		From("consultations.consultations c").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build count consultations SQL: %w", err)
	}

	var items []ConsultationSummaryRow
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

		type rawItem struct {
			row        ConsultationSummaryRow
			summaryCT  []byte
			refNotesCT []byte
		}
		raws := make([]rawItem, 0)
		for rows.Next() {
			var r rawItem
			if sErr := rows.Scan(
				&r.row.ConsultationID, &r.row.QueueEntryID, &r.row.PatientID, &r.row.TriagePriority, &r.row.Status, &r.row.CalledBy,
				&r.row.ClinicianID, &r.row.OutcomeCode, &r.summaryCT, &r.row.ReferralSpecialty, &r.refNotesCT,
				&r.row.CalledAt, &r.row.StartedAt, &r.row.CompletedAt,
				&r.row.PersonalDataErased,
			); sErr != nil {
				return sErr
			}
			raws = append(raws, r)
		}
		if rErr := rows.Err(); rErr != nil {
			return rErr
		}

		sessions := crypto.NewSessionCache(q.env)
		defer sessions.Close()
		items = make([]ConsultationSummaryRow, 0, len(raws))
		for i := range raws {
			if hErr := q.hydrateEncryptedFields(txCtx, tx, sessions, raws[i].summaryCT, raws[i].refNotesCT, &raws[i].row); hErr != nil {
				return hErr
			}
			items = append(items, raws[i].row)
		}
		return nil
	})
	return items, total, err
}

// ListConsultationNotes returns the ordered notes timeline for a consultation (redacted after erasure).
func (q *ConsultationQueries) ListConsultationNotes(ctx context.Context, consultationID string, limit, offset int) ([]ConsultationNoteRow, int64, error) {
	lim, off, err := pagination.Validate(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	var items []ConsultationNoteRow
	var total int64
	err = schemaiso.InReadRepeatableTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var exists string
		if chkErr := tx.QueryRow(txCtx, `SELECT consultation_id FROM consultations.consultations WHERE consultation_id = $1`, consultationID).Scan(&exists); errors.Is(chkErr, pgx.ErrNoRows) {
			return public.ErrNotFound
		} else if chkErr != nil {
			return chkErr
		}

		if cErr := tx.QueryRow(txCtx, `SELECT COUNT(*) FROM consultations.consultation_notes WHERE consultation_id = $1`, consultationID).Scan(&total); cErr != nil {
			return cErr
		}

		listSQL, listArgs, bErr := psql.
			Select("note_id", "consultation_id", "patient_id", "clinician_id", "note_text", "redacted", "recorded_at").
			From("consultations.consultation_notes").
			Where(sq.Eq{"consultation_id": consultationID}).
			OrderBy("recorded_at ASC", "note_id ASC").
			Limit(lim).
			Offset(off).
			ToSql()
		if bErr != nil {
			return fmt.Errorf("build list consultation notes SQL: %w", bErr)
		}
		rows, qErr := tx.Query(txCtx, listSQL, listArgs...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()

		type rawNote struct {
			row       ConsultationNoteRow
			patientID string
			noteCT    []byte
		}
		raws := make([]rawNote, 0)
		for rows.Next() {
			var r rawNote
			if sErr := rows.Scan(&r.row.NoteID, &r.row.ConsultationID, &r.patientID, &r.row.ClinicianID, &r.noteCT, &r.row.Redacted, &r.row.RecordedAt); sErr != nil {
				return sErr
			}
			raws = append(raws, r)
		}
		if rErr := rows.Err(); rErr != nil {
			return rErr
		}

		sessions := crypto.NewSessionCache(q.env)
		defer sessions.Close()
		items = make([]ConsultationNoteRow, 0, len(raws))
		for i := range raws {
			if raws[i].row.Redacted || len(raws[i].noteCT) == 0 {
				raws[i].row.Redacted = true
				raws[i].row.NoteText = nil
				items = append(items, raws[i].row)
				continue
			}
			key, kErr := q.keyStore.GetActiveKey(txCtx, tx, PatientKeyScope, raws[i].patientID)
			if errors.Is(kErr, encryption.ErrKeyNotFound) {
				raws[i].row.Redacted = true
				raws[i].row.NoteText = nil
				items = append(items, raws[i].row)
				continue
			}
			if kErr != nil {
				return kErr
			}
			sess, oErr := sessions.Open(txCtx, key)
			if oErr != nil {
				return oErr
			}
			aad, aErr := messaging.BuildAAD(raws[i].patientID, "Consultation", "consultations")
			if aErr != nil {
				return aErr
			}
			pt, dErr := sess.Decrypt(raws[i].noteCT, aad)
			if dErr != nil {
				return dErr
			}
			s := string(pt)
			raws[i].row.NoteText = &s
			items = append(items, raws[i].row)
		}
		return nil
	})
	return items, total, err
}

func (q *ConsultationQueries) hydrateEncryptedFields(
	ctx context.Context,
	tx pgx.Tx,
	sessions *crypto.SessionCache,
	summaryCT, refNotesCT []byte,
	out *ConsultationSummaryRow,
) error {
	if out.PersonalDataErased {
		out.OutcomeSummary = nil
		out.ReferralNotes = nil
		return nil
	}
	if len(summaryCT) == 0 && len(refNotesCT) == 0 {
		return nil
	}
	key, err := q.keyStore.GetActiveKey(ctx, tx, PatientKeyScope, out.PatientID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		out.PersonalDataErased = true
		out.OutcomeSummary = nil
		out.ReferralNotes = nil
		return nil
	}
	if err != nil {
		return err
	}
	sess, err := sessions.Open(ctx, key)
	if err != nil {
		return err
	}
	aad, err := messaging.BuildAAD(out.PatientID, "Consultation", "consultations")
	if err != nil {
		return err
	}
	if len(summaryCT) > 0 {
		pt, dErr := sess.Decrypt(summaryCT, aad)
		if dErr != nil {
			return dErr
		}
		s := string(pt)
		out.OutcomeSummary = &s
	}
	if len(refNotesCT) > 0 {
		pt, dErr := sess.Decrypt(refNotesCT, aad)
		if dErr != nil {
			return dErr
		}
		s := string(pt)
		out.ReferralNotes = &s
	}
	return nil
}
