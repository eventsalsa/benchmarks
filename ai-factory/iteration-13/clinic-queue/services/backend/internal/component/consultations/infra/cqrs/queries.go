package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"

	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	queriesv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v2"
)

const (
	defaultPageLimit = 50
	maxPageLimit     = 200
)

// QueryHandlers serves read-only consultations queries via the consultations_ro role-scoped pool.
type QueryHandlers struct {
	roDB     cqrspostgres.TxBeginner
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

// NewQueryHandlers constructs consultations QueryHandlers.
func NewQueryHandlers(roDB cqrspostgres.TxBeginner, env *envelope.Envelope, keyStore *encpostgres.Store) *QueryHandlers {
	return &QueryHandlers{roDB: roDB, env: env, keyStore: keyStore}
}

// GetPatientProfile returns a patient profile view with encrypted fields decrypted (or nil if erased).
func (q *QueryHandlers) GetPatientProfile(ctx context.Context, req *queriesv1.GetPatientProfile) (*queriesv1.PatientProfileView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetPatientId()); err != nil {
		return nil, public.ErrNotFound
	}
	var out *queriesv1.PatientProfileView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			id         string
			nameCT     *string
			dobCT      *string
			erased     bool
			recordedAt *time.Time
			erasedAt   *time.Time
		)
		err := tx.QueryRow(txCtx, `
			SELECT patient_id, full_name_ct, date_of_birth_ct, erased, recorded_at, erased_at
			FROM consultations.patient_profiles
			WHERE patient_id = $1
		`, req.GetPatientId()).Scan(&id, &nameCT, &dobCT, &erased, &recordedAt, &erasedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("query patient_profiles: %w", err)
		}
		v := &queriesv1.PatientProfileView{PatientId: id, Erased: erased}
		if recordedAt != nil {
			v.RecordedAt = timestamppb.New(*recordedAt)
		}
		if erasedAt != nil {
			v.ErasedAt = timestamppb.New(*erasedAt)
		}
		if !erased {
			sessions := concrypto.NewSessionCache(q.env)
			defer sessions.Close()
			deps := concrypto.CodecDeps{DBTX: tx, KeyStore: q.keyStore, Sessions: sessions}
			if nameCT != nil && *nameCT != "" {
				aad, aadErr := messaging.BuildAAD(id, "patient_profiles.full_name", persistence.SchemaName)
				if aadErr != nil {
					return aadErr
				}
				val, dErr := concrypto.DecryptString(txCtx, deps, id, *nameCT, aad)
				if dErr != nil {
					return dErr
				}
				if val != "" {
					v.FullName = &val
				}
			}
			if dobCT != nil && *dobCT != "" {
				aad, aadErr := messaging.BuildAAD(id, "patient_profiles.date_of_birth", persistence.SchemaName)
				if aadErr != nil {
					return aadErr
				}
				val, dErr := concrypto.DecryptString(txCtx, deps, id, *dobCT, aad)
				if dErr != nil {
					return dErr
				}
				if val != "" {
					v.DateOfBirth = &val
				}
			}
		}
		out = v
		return nil
	})
	return out, err
}

// GetConsultation returns a consultation view with encrypted notes decrypted (or nil if patient erased).
func (q *QueryHandlers) GetConsultation(ctx context.Context, req *queriesv1.GetConsultation) (*queriesv1.ConsultationView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetConsultationId()); err != nil {
		return nil, public.ErrNotFound
	}
	var out *queriesv1.ConsultationView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		sessions := concrypto.NewSessionCache(q.env)
		defer sessions.Close()
		deps := concrypto.CodecDeps{DBTX: tx, KeyStore: q.keyStore, Sessions: sessions}
		row := tx.QueryRow(txCtx, `
			SELECT consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code,
			       clinician_id, status, clinical_notes_ct, outcome_code, outcome_summary_ct,
			       patient_erased, opened_at, started_at, completed_at, aborted_at
			FROM consultations.consultation_summaries
			WHERE consultation_id = $1
		`, req.GetConsultationId())
		v, err := q.scanConsultation(txCtx, deps, row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return err
		}
		out = v
		return nil
	})
	return out, err
}

// ListConsultations returns consultations filtered optionally by patient_id and status with bounded pagination.
func (q *QueryHandlers) ListConsultations(ctx context.Context, req *queriesv1.ListConsultations) (*queriesv1.ConsultationListView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	limit := req.GetLimit()
	if limit <= 0 {
		limit = defaultPageLimit
	} else if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if req.GetOffset() < 0 {
		return nil, public.ErrInvalidInput
	}
	patientID := req.GetPatientId()
	if patientID != "" {
		if _, err := uuid.Parse(patientID); err != nil {
			return nil, public.ErrInvalidInput
		}
	}
	status := req.GetStatusFilter()
	if status != "" && !isValidStatus(status) {
		return nil, public.ErrInvalidInput
	}

	var out *queriesv1.ConsultationListView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var total int64
		countSQL := `SELECT COUNT(*) FROM consultations.consultation_summaries WHERE ($1 = '' OR patient_id::text = $1) AND ($2 = '' OR status = $2)`
		if err := tx.QueryRow(txCtx, countSQL, patientID, status).Scan(&total); err != nil {
			return fmt.Errorf("count consultations: %w", err)
		}
		rows, err := tx.Query(txCtx, `
			SELECT consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code,
			       clinician_id, status, clinical_notes_ct, outcome_code, outcome_summary_ct,
			       patient_erased, opened_at, started_at, completed_at, aborted_at
			FROM consultations.consultation_summaries
			WHERE ($1 = '' OR patient_id::text = $1) AND ($2 = '' OR status = $2)
			ORDER BY opened_at DESC, consultation_id DESC
			LIMIT $3 OFFSET $4
		`, patientID, status, limit, req.GetOffset())
		if err != nil {
			return fmt.Errorf("list consultations: %w", err)
		}
		defer rows.Close()

		sessions := concrypto.NewSessionCache(q.env)
		defer sessions.Close()
		deps := concrypto.CodecDeps{DBTX: tx, KeyStore: q.keyStore, Sessions: sessions}

		items := make([]*queriesv1.ConsultationView, 0)
		for rows.Next() {
			v, scanErr := q.scanConsultation(txCtx, deps, rows)
			if scanErr != nil {
				return scanErr
			}
			items = append(items, v)
		}
		if rows.Err() != nil {
			return rows.Err()
		}
		out = &queriesv1.ConsultationListView{Consultations: items, Total: total}
		return nil
	})
	return out, err
}

func (q *QueryHandlers) scanConsultation(ctx context.Context, deps concrypto.CodecDeps, row pgx.Row) (*queriesv1.ConsultationView, error) {
	var (
		v           queriesv1.ConsultationView
		notesCT     *string
		summaryCT   *string
		openedAt    time.Time
		startedAt   *time.Time
		completedAt *time.Time
		abortedAt   *time.Time
	)
	if err := row.Scan(
		&v.ConsultationId, &v.QueueId, &v.EntryId, &v.PatientId, &v.TicketNumber, &v.RoomCode,
		&v.ClinicianId, &v.Status, &notesCT, &v.OutcomeCode, &summaryCT,
		&v.PatientErased, &openedAt, &startedAt, &completedAt, &abortedAt,
	); err != nil {
		return nil, err
	}
	v.OpenedAt = timestamppb.New(openedAt)
	if startedAt != nil {
		v.StartedAt = timestamppb.New(*startedAt)
	}
	if completedAt != nil {
		v.CompletedAt = timestamppb.New(*completedAt)
	}
	if abortedAt != nil {
		v.AbortedAt = timestamppb.New(*abortedAt)
	}
	if !v.PatientErased {
		if notesCT != nil && *notesCT != "" {
			aad, err := messaging.BuildAAD(v.PatientId, "consultation_summaries.clinical_notes", persistence.SchemaName)
			if err != nil {
				return nil, err
			}
			val, err := concrypto.DecryptString(ctx, deps, v.PatientId, *notesCT, aad)
			if err != nil {
				return nil, err
			}
			if val != "" {
				v.ClinicalNotes = &val
			}
		}
		if summaryCT != nil && *summaryCT != "" {
			aad, err := messaging.BuildAAD(v.PatientId, "consultation_summaries.outcome_summary", persistence.SchemaName)
			if err != nil {
				return nil, err
			}
			val, err := concrypto.DecryptString(ctx, deps, v.PatientId, *summaryCT, aad)
			if err != nil {
				return nil, err
			}
			if val != "" {
				v.OutcomeSummary = &val
			}
		}
	}
	return &v, nil
}

// GetConsultationV2 returns a consultation view including triage priority and referral metadata/notes (scrubbed if erased).
func (q *QueryHandlers) GetConsultationV2(ctx context.Context, req *queriesv2.GetConsultation) (*queriesv2.ConsultationView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetConsultationId()); err != nil {
		return nil, public.ErrNotFound
	}
	var out *queriesv2.ConsultationView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		sessions := concrypto.NewSessionCache(q.env)
		defer sessions.Close()
		deps := concrypto.CodecDeps{DBTX: tx, KeyStore: q.keyStore, Sessions: sessions}
		row := tx.QueryRow(txCtx, `
			SELECT consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code, triage_priority,
			       clinician_id, status, clinical_notes_ct, outcome_code, outcome_summary_ct,
			       referral_specialty, referral_notes_ct,
			       patient_erased, opened_at, started_at, completed_at, aborted_at
			FROM consultations.consultation_summaries
			WHERE consultation_id = $1
		`, req.GetConsultationId())
		v, err := q.scanConsultationV2(txCtx, deps, row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return err
		}
		out = v
		return nil
	})
	return out, err
}

// ListConsultationsV2 returns consultations including triage priority and referral metadata/notes.
func (q *QueryHandlers) ListConsultationsV2(ctx context.Context, req *queriesv2.ListConsultations) (*queriesv2.ConsultationListView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	limit := req.GetLimit()
	if limit <= 0 {
		limit = defaultPageLimit
	} else if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if req.GetOffset() < 0 {
		return nil, public.ErrInvalidInput
	}
	patientID := req.GetPatientId()
	if patientID != "" {
		if _, err := uuid.Parse(patientID); err != nil {
			return nil, public.ErrInvalidInput
		}
	}
	status := req.GetStatusFilter()
	if status != "" && !isValidStatus(status) {
		return nil, public.ErrInvalidInput
	}

	var out *queriesv2.ConsultationListView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var total int64
		countSQL := `SELECT COUNT(*) FROM consultations.consultation_summaries WHERE ($1 = '' OR patient_id::text = $1) AND ($2 = '' OR status = $2)`
		if err := tx.QueryRow(txCtx, countSQL, patientID, status).Scan(&total); err != nil {
			return fmt.Errorf("count consultations: %w", err)
		}
		rows, err := tx.Query(txCtx, `
			SELECT consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code, triage_priority,
			       clinician_id, status, clinical_notes_ct, outcome_code, outcome_summary_ct,
			       referral_specialty, referral_notes_ct,
			       patient_erased, opened_at, started_at, completed_at, aborted_at
			FROM consultations.consultation_summaries
			WHERE ($1 = '' OR patient_id::text = $1) AND ($2 = '' OR status = $2)
			ORDER BY opened_at DESC, consultation_id DESC
			LIMIT $3 OFFSET $4
		`, patientID, status, limit, req.GetOffset())
		if err != nil {
			return fmt.Errorf("list consultations v2: %w", err)
		}
		defer rows.Close()

		sessions := concrypto.NewSessionCache(q.env)
		defer sessions.Close()
		deps := concrypto.CodecDeps{DBTX: tx, KeyStore: q.keyStore, Sessions: sessions}

		items := make([]*queriesv2.ConsultationView, 0)
		for rows.Next() {
			v, scanErr := q.scanConsultationV2(txCtx, deps, rows)
			if scanErr != nil {
				return scanErr
			}
			items = append(items, v)
		}
		if rows.Err() != nil {
			return rows.Err()
		}
		out = &queriesv2.ConsultationListView{Consultations: items, Total: total}
		return nil
	})
	return out, err
}

func (q *QueryHandlers) scanConsultationV2(ctx context.Context, deps concrypto.CodecDeps, row pgx.Row) (*queriesv2.ConsultationView, error) {
	var (
		v           queriesv2.ConsultationView
		notesCT     *string
		summaryCT   *string
		refNotesCT  []byte
		openedAt    time.Time
		startedAt   *time.Time
		completedAt *time.Time
		abortedAt   *time.Time
	)
	if err := row.Scan(
		&v.ConsultationId, &v.QueueId, &v.EntryId, &v.PatientId, &v.TicketNumber, &v.RoomCode, &v.TriagePriority,
		&v.ClinicianId, &v.Status, &notesCT, &v.OutcomeCode, &summaryCT,
		&v.ReferralSpecialty, &refNotesCT,
		&v.PatientErased, &openedAt, &startedAt, &completedAt, &abortedAt,
	); err != nil {
		return nil, err
	}
	v.OpenedAt = timestamppb.New(openedAt)
	if startedAt != nil {
		v.StartedAt = timestamppb.New(*startedAt)
	}
	if completedAt != nil {
		v.CompletedAt = timestamppb.New(*completedAt)
	}
	if abortedAt != nil {
		v.AbortedAt = timestamppb.New(*abortedAt)
	}
	if !v.PatientErased {
		if notesCT != nil && *notesCT != "" {
			aad, err := messaging.BuildAAD(v.PatientId, "consultation_summaries.clinical_notes", persistence.SchemaName)
			if err != nil {
				return nil, err
			}
			val, err := concrypto.DecryptString(ctx, deps, v.PatientId, *notesCT, aad)
			if err != nil {
				return nil, err
			}
			if val != "" {
				v.ClinicalNotes = &val
			}
		}
		if summaryCT != nil && *summaryCT != "" {
			aad, err := messaging.BuildAAD(v.PatientId, "consultation_summaries.outcome_summary", persistence.SchemaName)
			if err != nil {
				return nil, err
			}
			val, err := concrypto.DecryptString(ctx, deps, v.PatientId, *summaryCT, aad)
			if err != nil {
				return nil, err
			}
			if val != "" {
				v.OutcomeSummary = &val
			}
		}
		if len(refNotesCT) > 0 {
			aad, err := messaging.BuildAAD(v.PatientId, "consultation_summaries.referral_notes", persistence.SchemaName)
			if err != nil {
				return nil, err
			}
			plain, err := concrypto.DecryptBytes(ctx, deps, v.PatientId, refNotesCT, aad)
			if err != nil {
				return nil, err
			}
			if len(plain) > 0 {
				val := string(plain)
				v.ReferralNotes = &val
			}
		}
	}
	return &v, nil
}

func isValidStatus(s string) bool {
	switch s {
	case "pending", "in_progress", "completed", "aborted":
		return true
	default:
		return false
	}
}
