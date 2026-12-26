package cqrs

import (
	"context"
	"errors"
	"strings"
	"time"

	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
)

type qryFn[Q any, R any] func(ctx context.Context, q Q) (R, error)

func (f qryFn[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

// QueryDeps groups dependencies for consultations query handlers.
type QueryDeps struct {
	Pool   *pgxpool.Pool
	Crypto *persistence.Crypto
}

// RegisterQueryHandlers registers all consultations query handlers on bus.
func RegisterQueryHandlers(bus *query.Bus, deps QueryDeps) error {
	if err := query.Register(bus, qryFn[*queriesv1.GetConsultation, *queriesv1.ConsultationView](func(ctx context.Context, q *queriesv1.GetConsultation) (*queriesv1.ConsultationView, error) {
		sessions := persistence.NewSessionCache(deps.Crypto.KeyStore, deps.Crypto.Env)
		defer sessions.Close()

		row := deps.Pool.QueryRow(ctx, `
			SELECT consultation_id::text, entry_id::text, patient_id::text, room, status,
			       clinician_id, notes_enc, outcome, patient_data_erased,
			       prepared_at, started_at, completed_at, erased_at
			FROM consultations.consultations_summary
			WHERE consultation_id = $1
		`, q.GetConsultationId())
		v, err := scanConsultationRow(ctx, deps, sessions, row)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, public.ErrConsultationNotFound
		}
		return v, err
	})); err != nil {
		return err
	}

	if err := query.Register(bus, qryFn[*queriesv1.ListConsultations, *queriesv1.ConsultationListView](func(ctx context.Context, q *queriesv1.ListConsultations) (*queriesv1.ConsultationListView, error) {
		var (
			conds []string
			args  []any
		)
		if q.GetPatientId() != "" {
			args = append(args, q.GetPatientId())
			conds = append(conds, "patient_id = $"+itoa(len(args)))
		}
		if q.GetStatus() != "" {
			args = append(args, q.GetStatus())
			conds = append(conds, "status = $"+itoa(len(args)))
		}
		sql := `
			SELECT consultation_id::text, entry_id::text, patient_id::text, room, status,
			       clinician_id, notes_enc, outcome, patient_data_erased,
			       prepared_at, started_at, completed_at, erased_at
			FROM consultations.consultations_summary`
		if len(conds) > 0 {
			sql += " WHERE " + strings.Join(conds, " AND ")
		}
		sql += " ORDER BY prepared_at ASC"

		rows, err := deps.Pool.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		sessions := persistence.NewSessionCache(deps.Crypto.KeyStore, deps.Crypto.Env)
		defer sessions.Close()

		out := &queriesv1.ConsultationListView{}
		for rows.Next() {
			v, err := scanConsultationRow(ctx, deps, sessions, rows)
			if err != nil {
				return nil, err
			}
			out.Consultations = append(out.Consultations, v)
		}
		return out, rows.Err()
	})); err != nil {
		return err
	}

	return nil
}

func itoa(n int) string {
	if n == 1 {
		return "1"
	}
	return "2"
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanConsultationRow(ctx context.Context, deps QueryDeps, sessions *persistence.SessionCache, r rowScanner) (*queriesv1.ConsultationView, error) {
	var (
		cid, eid, pid, room, status, clinicianID, outcome string
		notesEnc                                          []byte
		erased                                            bool
		preparedAt                                        time.Time
		startedAt, completedAt, erasedAt                  *time.Time
	)
	if err := r.Scan(&cid, &eid, &pid, &room, &status, &clinicianID, &notesEnc, &outcome, &erased, &preparedAt, &startedAt, &completedAt, &erasedAt); err != nil {
		return nil, err
	}
	notes, err := deps.Crypto.DecryptBytes(ctx, deps.Pool, sessions, pid, "notes", notesEnc)
	if err != nil {
		return nil, err
	}
	v := &queriesv1.ConsultationView{
		ConsultationId:    cid,
		EntryId:           eid,
		PatientId:         pid,
		Room:              room,
		Status:            status,
		ClinicianId:       clinicianID,
		Notes:             notes,
		Outcome:           outcome,
		PatientDataErased: erased,
		PreparedAt:        timestamppb.New(preparedAt),
	}
	if startedAt != nil {
		v.StartedAt = timestamppb.New(*startedAt)
	}
	if completedAt != nil {
		v.CompletedAt = timestamppb.New(*completedAt)
	}
	if erasedAt != nil {
		v.ErasedAt = timestamppb.New(*erasedAt)
	}
	return v, nil
}
