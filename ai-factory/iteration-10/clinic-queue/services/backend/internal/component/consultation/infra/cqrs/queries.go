package cqrs

import (
	"context"
	"errors"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
	"github.com/clinic-queue/backend/internal/component/consultation/public"
	"github.com/clinic-queue/backend/internal/component/consultation/public/queries"
)

// RegisterConsultationQueries mounts consultation read handlers on query.Bus.
func RegisterConsultationQueries(bus *query.Bus, pool *pgxpool.Pool, crypto *persistence.CryptoDeps) error {
	if err := query.Register(bus, query.Func[queries.GetConsultationV1, queries.ConsultationDTO](func(ctx context.Context, q queries.GetConsultationV1) (queries.ConsultationDTO, error) {
		var dto queries.ConsultationDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var cidStr, eidStr, pidStr string
			var triageEnc, notesEnc, diagEnc []byte
			err := tx.QueryRow(ctx, `
				SELECT consultation_id, entry_id, patient_id, room, triage_reason_enc,
					clinician_id, clinical_notes_enc, diagnosis_summary_enc,
					status, opened_at, recorded_at, erased_at
				FROM consultation.consultation_records
				WHERE consultation_id = $1
			`, q.ConsultationID.String()).Scan(
				&cidStr, &eidStr, &pidStr, &dto.Room, &triageEnc,
				&dto.ClinicianID, &notesEnc, &diagEnc,
				&dto.Status, &dto.OpenedAt, &dto.RecordedAt, &dto.ErasedAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrConsultationNotFound
			}
			if err != nil {
				return err
			}
			dto.ConsultationID = uuid.MustParse(cidStr)
			dto.EntryID = uuid.MustParse(eidStr)
			dto.PatientID = uuid.MustParse(pidStr)
			if dto.Status != "erased" {
				sc := crypto.NewSessionCache(tx)
				defer sc.Close()
				tr, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "cr.triage_reason", triageEnc)
				if err != nil {
					return err
				}
				notes, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "cr.clinical_notes", notesEnc)
				if err != nil {
					return err
				}
				diag, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "cr.diagnosis_summary", diagEnc)
				if err != nil {
					return err
				}
				dto.TriageReason = string(tr)
				dto.ClinicalNotes = string(notes)
				dto.DiagnosisSummary = string(diag)
			}
			return nil
		})
		return dto, err
	})); err != nil {
		return err
	}

	return query.Register(bus, query.Func[queries.ListConsultationsV1, []queries.ConsultationDTO](func(ctx context.Context, q queries.ListConsultationsV1) ([]queries.ConsultationDTO, error) {
		var out []queries.ConsultationDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var rows pgx.Rows
			var err error
			switch {
			case q.EntryID != nil:
				rows, err = tx.Query(ctx, `
					SELECT consultation_id, entry_id, patient_id, room, triage_reason_enc,
						clinician_id, clinical_notes_enc, diagnosis_summary_enc,
						status, opened_at, recorded_at, erased_at
					FROM consultation.consultation_records
					WHERE entry_id = $1
					ORDER BY opened_at ASC
				`, q.EntryID.String())
			case q.PatientID != nil:
				rows, err = tx.Query(ctx, `
					SELECT consultation_id, entry_id, patient_id, room, triage_reason_enc,
						clinician_id, clinical_notes_enc, diagnosis_summary_enc,
						status, opened_at, recorded_at, erased_at
					FROM consultation.consultation_records
					WHERE patient_id = $1
					ORDER BY opened_at ASC
				`, q.PatientID.String())
			default:
				rows, err = tx.Query(ctx, `
					SELECT consultation_id, entry_id, patient_id, room, triage_reason_enc,
						clinician_id, clinical_notes_enc, diagnosis_summary_enc,
						status, opened_at, recorded_at, erased_at
					FROM consultation.consultation_records
					ORDER BY opened_at ASC
				`)
			}
			if err != nil {
				return err
			}
			type rawRow struct {
				dto       queries.ConsultationDTO
				pidStr    string
				triageEnc []byte
				notesEnc  []byte
				diagEnc   []byte
			}
			var rawRows []rawRow
			for rows.Next() {
				var r rawRow
				var cidStr, eidStr string
				if err := rows.Scan(
					&cidStr, &eidStr, &r.pidStr, &r.dto.Room, &r.triageEnc,
					&r.dto.ClinicianID, &r.notesEnc, &r.diagEnc,
					&r.dto.Status, &r.dto.OpenedAt, &r.dto.RecordedAt, &r.dto.ErasedAt,
				); err != nil {
					rows.Close()
					return err
				}
				r.dto.ConsultationID = uuid.MustParse(cidStr)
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
				if r.dto.Status != "erased" {
					tr, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, r.pidStr, "cr.triage_reason", r.triageEnc)
					if err != nil {
						return err
					}
					notes, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, r.pidStr, "cr.clinical_notes", r.notesEnc)
					if err != nil {
						return err
					}
					diag, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, r.pidStr, "cr.diagnosis_summary", r.diagEnc)
					if err != nil {
						return err
					}
					r.dto.TriageReason = string(tr)
					r.dto.ClinicalNotes = string(notes)
					r.dto.DiagnosisSummary = string(diag)
				}
				out = append(out, r.dto)
			}
			return nil
		})
		return out, err
	}))
}
