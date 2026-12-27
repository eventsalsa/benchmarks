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

	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	queriesv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v2"
)

const (
	defaultPageLimit = 50
	maxPageLimit     = 200
)

// QueryHandlers serves read-only reception queries via the reception_ro role-scoped pool.
type QueryHandlers struct {
	roDB     cqrspostgres.TxBeginner
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

// NewQueryHandlers constructs reception QueryHandlers.
func NewQueryHandlers(roDB cqrspostgres.TxBeginner, env *envelope.Envelope, keyStore *encpostgres.Store) *QueryHandlers {
	return &QueryHandlers{roDB: roDB, env: env, keyStore: keyStore}
}

// GetPatient returns a patient view with encrypted PII decrypted (or nil if erased).
func (q *QueryHandlers) GetPatient(ctx context.Context, req *queriesv1.GetPatient) (*queriesv1.PatientView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetPatientId()); err != nil {
		return nil, public.ErrNotFound
	}
	var view *queriesv1.PatientView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			id           string
			fullNameCT   *string
			emailCT      *string
			phoneCT      *string
			dobCT        *string
			erased       bool
			registeredAt time.Time
			erasedAt     *time.Time
		)
		err := tx.QueryRow(txCtx, `
			SELECT patient_id, full_name_ct, email_ct, phone_ct, date_of_birth_ct, erased, registered_at, erased_at
			FROM reception.patient_directory
			WHERE patient_id = $1
		`, req.GetPatientId()).Scan(&id, &fullNameCT, &emailCT, &phoneCT, &dobCT, &erased, &registeredAt, &erasedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("query patient_directory: %w", err)
		}
		v := &queriesv1.PatientView{
			PatientId:    id,
			Erased:       erased,
			RegisteredAt: timestamppb.New(registeredAt),
		}
		if erasedAt != nil {
			v.ErasedAt = timestamppb.New(*erasedAt)
		}
		if !erased {
			sessions := reccrypto.NewSessionCache(q.env)
			defer sessions.Close()
			dec := func(field string, ct *string) (*string, error) {
				aad, aadErr := messaging.BuildAAD(id, "patient_directory."+field, persistence.SchemaName)
				if aadErr != nil {
					return nil, aadErr
				}
				return reccrypto.DecryptOptionalPtr(txCtx, q.env, q.keyStore, tx, sessions, id, ct, aad)
			}
			if v.FullName, err = dec("full_name", fullNameCT); err != nil {
				return err
			}
			if v.Email, err = dec("email", emailCT); err != nil {
				return err
			}
			if v.Phone, err = dec("phone", phoneCT); err != nil {
				return err
			}
			if v.DateOfBirth, err = dec("date_of_birth", dobCT); err != nil {
				return err
			}
		}
		view = v
		return nil
	})
	return view, err
}

// ListQueueBoard returns zero-PII queue entries with bounded pagination.
func (q *QueryHandlers) ListQueueBoard(ctx context.Context, req *queriesv1.ListQueueBoard) (*queriesv1.QueueBoardView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	queueID := queueIDOrDefault(req.GetQueueId())
	limit := clampLimit(req.GetLimit())
	offset := req.GetOffset()
	if offset < 0 {
		return nil, public.ErrInvalidInput
	}
	status := req.GetStatusFilter()
	if status != "" && !isValidQueueStatus(status) {
		return nil, public.ErrInvalidInput
	}

	var out *queriesv1.QueueBoardView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var total int64
		var countErr error
		if status == "" {
			countErr = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM reception.queue_board WHERE queue_id = $1`, queueID).Scan(&total)
		} else {
			countErr = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM reception.queue_board WHERE queue_id = $1 AND status = $2`, queueID, status).Scan(&total)
		}
		if countErr != nil {
			return fmt.Errorf("count queue_board: %w", countErr)
		}

		var rows pgx.Rows
		var qErr error
		if status == "" {
			rows, qErr = tx.Query(txCtx, `
				SELECT queue_id, entry_id, patient_id, ticket_number, priority, status, room_code, checked_in_at, called_at, closed_at
				FROM reception.queue_board
				WHERE queue_id = $1
				ORDER BY checked_in_at ASC, entry_id ASC
				LIMIT $2 OFFSET $3
			`, queueID, limit, offset)
		} else {
			rows, qErr = tx.Query(txCtx, `
				SELECT queue_id, entry_id, patient_id, ticket_number, priority, status, room_code, checked_in_at, called_at, closed_at
				FROM reception.queue_board
				WHERE queue_id = $1 AND status = $2
				ORDER BY checked_in_at ASC, entry_id ASC
				LIMIT $3 OFFSET $4
			`, queueID, status, limit, offset)
		}
		if qErr != nil {
			return fmt.Errorf("query queue_board: %w", qErr)
		}
		defer rows.Close()

		entries := make([]*queriesv1.QueueEntryView, 0)
		for rows.Next() {
			e, scanErr := scanQueueEntry(rows)
			if scanErr != nil {
				return scanErr
			}
			entries = append(entries, e)
		}
		if rows.Err() != nil {
			return rows.Err()
		}
		out = &queriesv1.QueueBoardView{QueueId: queueID, Entries: entries, Total: total}
		return nil
	})
	return out, err
}

// GetQueueEntry returns one zero-PII queue entry.
func (q *QueryHandlers) GetQueueEntry(ctx context.Context, req *queriesv1.GetQueueEntry) (*queriesv1.QueueEntryView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetEntryId()); err != nil {
		return nil, public.ErrNotFound
	}
	queueID := queueIDOrDefault(req.GetQueueId())

	var out *queriesv1.QueueEntryView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(txCtx, `
			SELECT queue_id, entry_id, patient_id, ticket_number, priority, status, room_code, checked_in_at, called_at, closed_at
			FROM reception.queue_board
			WHERE queue_id = $1 AND entry_id = $2
		`, queueID, req.GetEntryId())
		e, err := scanQueueEntry(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("query queue_board entry: %w", err)
		}
		out = e
		return nil
	})
	return out, err
}

// ListKioskCredentials returns metadata (never verifier hash or secret) for a patient's kiosk credentials.
func (q *QueryHandlers) ListKioskCredentials(ctx context.Context, req *queriesv1.ListKioskCredentials) (*queriesv1.KioskCredentialListView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetPatientId()); err != nil {
		return nil, public.ErrInvalidInput
	}
	limit := clampLimit(req.GetLimit())
	offset := req.GetOffset()
	if offset < 0 {
		return nil, public.ErrInvalidInput
	}

	var out *queriesv1.KioskCredentialListView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(txCtx, `
			SELECT credential_id, patient_id, status, failed_attempts, revoked_reason, expires_at, issued_at, revoked_at
			FROM reception.kiosk_credentials
			WHERE patient_id = $1
			ORDER BY issued_at DESC, credential_id DESC
			LIMIT $2 OFFSET $3
		`, req.GetPatientId(), limit, offset)
		if err != nil {
			return fmt.Errorf("query kiosk_credentials: %w", err)
		}
		defer rows.Close()

		creds := make([]*queriesv1.KioskCredentialView, 0)
		for rows.Next() {
			var (
				v         queriesv1.KioskCredentialView
				expiresAt time.Time
				issuedAt  time.Time
				revokedAt *time.Time
			)
			if err := rows.Scan(&v.CredentialId, &v.PatientId, &v.Status, &v.FailedAttempts, &v.RevokedReason, &expiresAt, &issuedAt, &revokedAt); err != nil {
				return err
			}
			v.ExpiresAt = timestamppb.New(expiresAt)
			v.IssuedAt = timestamppb.New(issuedAt)
			if revokedAt != nil {
				v.RevokedAt = timestamppb.New(*revokedAt)
			}
			creds = append(creds, &v)
		}
		if rows.Err() != nil {
			return rows.Err()
		}
		out = &queriesv1.KioskCredentialListView{Credentials: creds}
		return nil
	})
	return out, err
}

func scanQueueEntry(row pgx.Row) (*queriesv1.QueueEntryView, error) {
	var (
		v           queriesv1.QueueEntryView
		checkedInAt time.Time
		calledAt    *time.Time
		closedAt    *time.Time
	)
	if err := row.Scan(&v.QueueId, &v.EntryId, &v.PatientId, &v.TicketNumber, &v.Priority, &v.Status, &v.RoomCode, &checkedInAt, &calledAt, &closedAt); err != nil {
		return nil, err
	}
	v.CheckedInAt = timestamppb.New(checkedInAt)
	if calledAt != nil {
		v.CalledAt = timestamppb.New(*calledAt)
	}
	if closedAt != nil {
		v.ClosedAt = timestamppb.New(*closedAt)
	}
	return &v, nil
}

// ListQueueBoardV2 returns zero-PII queue entries including escalation reason and referral metadata.
func (q *QueryHandlers) ListQueueBoardV2(ctx context.Context, req *queriesv2.ListQueueBoard) (*queriesv2.QueueBoardView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	queueID := queueIDOrDefault(req.GetQueueId())
	limit := clampLimit(req.GetLimit())
	offset := req.GetOffset()
	if offset < 0 {
		return nil, public.ErrInvalidInput
	}
	status := req.GetStatusFilter()
	if status != "" && !isValidQueueStatus(status) {
		return nil, public.ErrInvalidInput
	}

	var out *queriesv2.QueueBoardView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var total int64
		var countErr error
		if status == "" {
			countErr = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM reception.queue_board WHERE queue_id = $1`, queueID).Scan(&total)
		} else {
			countErr = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM reception.queue_board WHERE queue_id = $1 AND status = $2`, queueID, status).Scan(&total)
		}
		if countErr != nil {
			return fmt.Errorf("count queue_board: %w", countErr)
		}

		var rows pgx.Rows
		var qErr error
		if status == "" {
			rows, qErr = tx.Query(txCtx, `
				SELECT queue_id, entry_id, patient_id, ticket_number, priority, escalation_reason, status, room_code,
				       referral_requested, referral_specialty, checked_in_at, called_at, closed_at
				FROM reception.queue_board
				WHERE queue_id = $1
				ORDER BY
					CASE priority WHEN 'emergency' THEN 3 WHEN 'urgent' THEN 2 WHEN 'normal' THEN 1 ELSE 0 END DESC,
					checked_in_at ASC, entry_id ASC
				LIMIT $2 OFFSET $3
			`, queueID, limit, offset)
		} else {
			rows, qErr = tx.Query(txCtx, `
				SELECT queue_id, entry_id, patient_id, ticket_number, priority, escalation_reason, status, room_code,
				       referral_requested, referral_specialty, checked_in_at, called_at, closed_at
				FROM reception.queue_board
				WHERE queue_id = $1 AND status = $2
				ORDER BY
					CASE priority WHEN 'emergency' THEN 3 WHEN 'urgent' THEN 2 WHEN 'normal' THEN 1 ELSE 0 END DESC,
					checked_in_at ASC, entry_id ASC
				LIMIT $3 OFFSET $4
			`, queueID, status, limit, offset)
		}
		if qErr != nil {
			return fmt.Errorf("query queue_board v2: %w", qErr)
		}
		defer rows.Close()

		entries := make([]*queriesv2.QueueEntryView, 0)
		for rows.Next() {
			e, scanErr := scanQueueEntryV2(rows)
			if scanErr != nil {
				return scanErr
			}
			entries = append(entries, e)
		}
		if rows.Err() != nil {
			return rows.Err()
		}
		out = &queriesv2.QueueBoardView{QueueId: queueID, Entries: entries, Total: total}
		return nil
	})
	return out, err
}

// GetQueueEntryV2 returns one zero-PII queue entry including escalation reason and referral metadata.
func (q *QueryHandlers) GetQueueEntryV2(ctx context.Context, req *queriesv2.GetQueueEntry) (*queriesv2.QueueEntryView, error) {
	if req == nil {
		return nil, public.ErrInvalidInput
	}
	if _, err := uuid.Parse(req.GetEntryId()); err != nil {
		return nil, public.ErrNotFound
	}
	queueID := queueIDOrDefault(req.GetQueueId())

	var out *queriesv2.QueueEntryView
	err := cqrspostgres.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(txCtx, `
			SELECT queue_id, entry_id, patient_id, ticket_number, priority, escalation_reason, status, room_code,
			       referral_requested, referral_specialty, checked_in_at, called_at, closed_at
			FROM reception.queue_board
			WHERE queue_id = $1 AND entry_id = $2
		`, queueID, req.GetEntryId())
		e, err := scanQueueEntryV2(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("query queue_board entry v2: %w", err)
		}
		out = e
		return nil
	})
	return out, err
}

func scanQueueEntryV2(row pgx.Row) (*queriesv2.QueueEntryView, error) {
	var (
		v           queriesv2.QueueEntryView
		checkedInAt time.Time
		calledAt    *time.Time
		closedAt    *time.Time
	)
	if err := row.Scan(
		&v.QueueId, &v.EntryId, &v.PatientId, &v.TicketNumber, &v.Priority, &v.EscalationReason,
		&v.Status, &v.RoomCode, &v.ReferralRequested, &v.ReferralSpecialty,
		&checkedInAt, &calledAt, &closedAt,
	); err != nil {
		return nil, err
	}
	v.CheckedInAt = timestamppb.New(checkedInAt)
	if calledAt != nil {
		v.CalledAt = timestamppb.New(*calledAt)
	}
	if closedAt != nil {
		v.ClosedAt = timestamppb.New(*closedAt)
	}
	return &v, nil
}

func clampLimit(limit int32) int32 {
	if limit <= 0 {
		return defaultPageLimit
	}
	if limit > maxPageLimit {
		return maxPageLimit
	}
	return limit
}

func isValidQueueStatus(s string) bool {
	switch s {
	case "waiting", "called", "cancelled", "no_show", "completed":
		return true
	default:
		return false
	}
}
