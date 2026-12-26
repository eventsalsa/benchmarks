package cqrs

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
)

type qryFn[Q any, R any] func(ctx context.Context, q Q) (R, error)

func (f qryFn[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

// QueryDeps groups dependencies for reception query handlers.
type QueryDeps struct {
	Pool   *pgxpool.Pool
	Crypto *persistence.Crypto
}

// RegisterQueryHandlers registers all reception query handlers on bus.
func RegisterQueryHandlers(bus *query.Bus, deps QueryDeps) error {
	if err := query.Register(bus, qryFn[*queriesv1.GetPatient, *queriesv1.PatientView](func(ctx context.Context, q *queriesv1.GetPatient) (*queriesv1.PatientView, error) {
		var (
			pidStr, erasureReason               string
			nameEnc, emailEnc, phoneEnc, dobEnc []byte
			erased                              bool
			registeredAt                        time.Time
			erasedAt                            *time.Time
		)
		err := deps.Pool.QueryRow(ctx, `
			SELECT patient_id::text, full_name_enc, email_enc, phone_enc, date_of_birth_enc,
			       erased, erasure_reason, registered_at, erased_at
			FROM reception.patients
			WHERE patient_id = $1
		`, q.GetPatientId()).Scan(&pidStr, &nameEnc, &emailEnc, &phoneEnc, &dobEnc, &erased, &erasureReason, &registeredAt, &erasedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, public.ErrPatientNotFound
		}
		if err != nil {
			return nil, err
		}

		sessions := persistence.NewSessionCache(deps.Crypto.KeyStore, deps.Crypto.Env)
		defer sessions.Close()

		fullName, err := deps.Crypto.DecryptBytes(ctx, deps.Pool, sessions, pidStr, "full_name", nameEnc)
		if err != nil {
			return nil, err
		}
		email, err := deps.Crypto.DecryptBytes(ctx, deps.Pool, sessions, pidStr, "email", emailEnc)
		if err != nil {
			return nil, err
		}
		phone, err := deps.Crypto.DecryptBytes(ctx, deps.Pool, sessions, pidStr, "phone", phoneEnc)
		if err != nil {
			return nil, err
		}
		dob, err := deps.Crypto.DecryptBytes(ctx, deps.Pool, sessions, pidStr, "date_of_birth", dobEnc)
		if err != nil {
			return nil, err
		}

		view := &queriesv1.PatientView{
			PatientId:     pidStr,
			FullName:      fullName,
			Email:         email,
			Phone:         phone,
			DateOfBirth:   dob,
			Erased:        erased,
			ErasureReason: erasureReason,
			RegisteredAt:  timestamppb.New(registeredAt),
		}
		if erasedAt != nil {
			view.ErasedAt = timestamppb.New(*erasedAt)
		}
		return view, nil
	})); err != nil {
		return err
	}

	if err := query.Register(bus, qryFn[*queriesv1.GetQueueEntry, *queriesv1.QueueEntryView](func(ctx context.Context, q *queriesv1.GetQueueEntry) (*queriesv1.QueueEntryView, error) {
		return scanQueueEntry(ctx, deps, `
			SELECT entry_id::text, patient_id::text, ticket_number, status, room,
			       reason_for_visit_enc, cancellation_reason, checked_in_at, called_at,
			       cancelled_at, no_show_at, completed_at
			FROM reception.queue_entries
			WHERE entry_id = $1
		`, q.GetEntryId())
	})); err != nil {
		return err
	}

	if err := query.Register(bus, qryFn[*queriesv1.ListQueueEntries, *queriesv1.QueueEntryListView](func(ctx context.Context, q *queriesv1.ListQueueEntries) (*queriesv1.QueueEntryListView, error) {
		var (
			rows pgx.Rows
			err  error
		)
		if q.GetStatus() != "" {
			rows, err = deps.Pool.Query(ctx, `
				SELECT entry_id::text, patient_id::text, ticket_number, status, room,
				       reason_for_visit_enc, cancellation_reason, checked_in_at, called_at,
				       cancelled_at, no_show_at, completed_at
				FROM reception.queue_entries
				WHERE status = $1
				ORDER BY ticket_number ASC
			`, q.GetStatus())
		} else {
			rows, err = deps.Pool.Query(ctx, `
				SELECT entry_id::text, patient_id::text, ticket_number, status, room,
				       reason_for_visit_enc, cancellation_reason, checked_in_at, called_at,
				       cancelled_at, no_show_at, completed_at
				FROM reception.queue_entries
				ORDER BY ticket_number ASC
			`)
		}
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		sessions := persistence.NewSessionCache(deps.Crypto.KeyStore, deps.Crypto.Env)
		defer sessions.Close()

		out := &queriesv1.QueueEntryListView{}
		for rows.Next() {
			v, err := scanQueueEntryRow(ctx, deps, sessions, rows)
			if err != nil {
				return nil, err
			}
			out.Entries = append(out.Entries, v)
		}
		return out, rows.Err()
	})); err != nil {
		return err
	}

	if err := query.Register(bus, qryFn[*queriesv1.LookupKioskCredential, *queriesv1.KioskCredentialView](func(ctx context.Context, q *queriesv1.LookupKioskCredential) (*queriesv1.KioskCredentialView, error) {
		var (
			cid, pid, status      string
			issuedAt, expiresAt   time.Time
			verifiedAt, revokedAt *time.Time
		)
		err := deps.Pool.QueryRow(ctx, `
			SELECT credential_id::text, patient_id::text, status, issued_at, expires_at, verified_at, revoked_at
			FROM reception.kiosk_credentials
			WHERE token_hash = $1
		`, q.GetTokenHash()).Scan(&cid, &pid, &status, &issuedAt, &expiresAt, &verifiedAt, &revokedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, public.ErrCredentialInvalid
		}
		if err != nil {
			return nil, err
		}
		v := &queriesv1.KioskCredentialView{
			CredentialId: cid,
			PatientId:    pid,
			Status:       status,
			IssuedAt:     timestamppb.New(issuedAt),
			ExpiresAt:    timestamppb.New(expiresAt),
		}
		if verifiedAt != nil {
			v.VerifiedAt = timestamppb.New(*verifiedAt)
		}
		if revokedAt != nil {
			v.RevokedAt = timestamppb.New(*revokedAt)
		}
		return v, nil
	})); err != nil {
		return err
	}

	return nil
}

func scanQueueEntry(ctx context.Context, deps QueryDeps, sql string, arg any) (*queriesv1.QueueEntryView, error) {
	sessions := persistence.NewSessionCache(deps.Crypto.KeyStore, deps.Crypto.Env)
	defer sessions.Close()

	row := deps.Pool.QueryRow(ctx, sql, arg)
	v, err := scanQueueEntryRow(ctx, deps, sessions, row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrQueueEntryNotFound
	}
	return v, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanQueueEntryRow(ctx context.Context, deps QueryDeps, sessions *persistence.SessionCache, r rowScanner) (*queriesv1.QueueEntryView, error) {
	var (
		eid, pid, status, room, cancelReason         string
		ticket                                       int64
		reasonEnc                                    []byte
		checkedInAt                                  time.Time
		calledAt, cancelledAt, noShowAt, completedAt *time.Time
	)
	if err := r.Scan(&eid, &pid, &ticket, &status, &room, &reasonEnc, &cancelReason, &checkedInAt, &calledAt, &cancelledAt, &noShowAt, &completedAt); err != nil {
		return nil, err
	}
	reason, err := deps.Crypto.DecryptBytes(ctx, deps.Pool, sessions, pid, "reason_for_visit", reasonEnc)
	if err != nil {
		return nil, err
	}
	v := &queriesv1.QueueEntryView{
		EntryId:            eid,
		PatientId:          pid,
		TicketNumber:       ticket,
		Status:             status,
		Room:               room,
		ReasonForVisit:     reason,
		CancellationReason: cancelReason,
		CheckedInAt:        timestamppb.New(checkedInAt),
	}
	if calledAt != nil {
		v.CalledAt = timestamppb.New(*calledAt)
	}
	if cancelledAt != nil {
		v.CancelledAt = timestamppb.New(*cancelledAt)
	}
	if noShowAt != nil {
		v.NoShowAt = timestamppb.New(*noShowAt)
	}
	if completedAt != nil {
		v.CompletedAt = timestamppb.New(*completedAt)
	}
	return v, nil
}
