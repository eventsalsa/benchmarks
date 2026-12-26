package cqrs

import (
	"context"
	"errors"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	"github.com/clinic-queue/backend/internal/component/reception/public"
	"github.com/clinic-queue/backend/internal/component/reception/public/queries"
)

// RegisterFollowUpQueries mounts follow-up read handlers on query.Bus.
func RegisterFollowUpQueries(bus *query.Bus, pool *pgxpool.Pool, crypto *persistence.CryptoDeps) error {
	if err := query.Register(bus, query.Func[queries.GetFollowUpV1, queries.FollowUpDTO](func(ctx context.Context, q queries.GetFollowUpV1) (queries.FollowUpDTO, error) {
		var dto queries.FollowUpDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var fidStr, pidStr string
			var reasonEnc []byte
			err := tx.QueryRow(ctx, `
				SELECT follow_up_id, patient_id, scheduled_for, reason_enc,
					status, cancel_reason, created_at, cancelled_at
				FROM reception.follow_ups
				WHERE follow_up_id = $1
			`, q.FollowUpID.String()).Scan(
				&fidStr, &pidStr, &dto.ScheduledFor, &reasonEnc,
				&dto.Status, &dto.CancelReason, &dto.CreatedAt, &dto.CancelledAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrFollowUpNotFound
			}
			if err != nil {
				return err
			}
			dto.FollowUpID = uuid.MustParse(fidStr)
			dto.PatientID = uuid.MustParse(pidStr)
			sc := crypto.NewSessionCache(tx)
			defer sc.Close()
			pt, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, pidStr, "fu.reason", reasonEnc)
			if err != nil {
				return err
			}
			dto.Reason = string(pt)
			return nil
		})
		return dto, err
	})); err != nil {
		return err
	}

	return query.Register(bus, query.Func[queries.ListFollowUpsV1, []queries.FollowUpDTO](func(ctx context.Context, q queries.ListFollowUpsV1) ([]queries.FollowUpDTO, error) {
		var out []queries.FollowUpDTO
		err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			var rows pgx.Rows
			var err error
			if q.PatientID != nil {
				rows, err = tx.Query(ctx, `
					SELECT follow_up_id, patient_id, scheduled_for, reason_enc,
						status, cancel_reason, created_at, cancelled_at
					FROM reception.follow_ups
					WHERE patient_id = $1
					ORDER BY scheduled_for ASC
				`, q.PatientID.String())
			} else {
				rows, err = tx.Query(ctx, `
					SELECT follow_up_id, patient_id, scheduled_for, reason_enc,
						status, cancel_reason, created_at, cancelled_at
					FROM reception.follow_ups
					ORDER BY scheduled_for ASC
				`)
			}
			if err != nil {
				return err
			}
			type rawRow struct {
				dto       queries.FollowUpDTO
				pidStr    string
				reasonEnc []byte
			}
			var rawRows []rawRow
			for rows.Next() {
				var r rawRow
				var fidStr string
				if err := rows.Scan(
					&fidStr, &r.pidStr, &r.dto.ScheduledFor, &r.reasonEnc,
					&r.dto.Status, &r.dto.CancelReason, &r.dto.CreatedAt, &r.dto.CancelledAt,
				); err != nil {
					rows.Close()
					return err
				}
				r.dto.FollowUpID = uuid.MustParse(fidStr)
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
				pt, err := sc.DecryptErasableBytes(ctx, persistence.KeyScopePatient, r.pidStr, "fu.reason", r.reasonEnc)
				if err != nil {
					return err
				}
				r.dto.Reason = string(pt)
				out = append(out, r.dto)
			}
			return nil
		})
		return out, err
	}))
}
