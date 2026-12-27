package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// QueueBoardRow represents one non-PII entry on the queue_board projection.
type QueueBoardRow struct {
	QueueEntryID                string
	PatientID                   string
	ClinicDay                   string
	QueueNumber                 int64
	Priority                    string
	Status                      string
	CalledBy                    *string
	CancelReason                *string
	CheckedInAt                 time.Time
	CalledAt                    *time.Time
	CancelledAt                 *time.Time
	MarkedNoShowAt              *time.Time
	SpecialistReferralRequested bool
	ReferralSpecialty           *string
	ReferralRequestedAt         *time.Time
	LastEscalatedFrom           *string
	LastEscalationReason        *string
	LastEscalatedBy             *string
	LastEscalatedAt             *time.Time
}

// QueueQueries serves read-only queries against reception.queue_entries.
type QueueQueries struct {
	roDB schemaiso.TxBeginner
}

// NewQueueQueries constructs a QueueQueries reader.
func NewQueueQueries(roDB schemaiso.TxBeginner) *QueueQueries {
	return &QueueQueries{roDB: roDB}
}

// ListQueueBoard returns entries ordered by triage tier (emergency > urgent > normal/standard),
// checked_in_at, and queue_number.
func (q *QueueQueries) ListQueueBoard(ctx context.Context, clinicDay string, status *string, limit, offset int) ([]QueueBoardRow, int64, error) {
	lim, off, err := pagination.Validate(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	preds := make(sq.And, 0, 2)
	if day := strings.TrimSpace(clinicDay); day != "" {
		if _, parseErr := time.Parse("2006-01-02", day); parseErr != nil {
			return nil, 0, fmt.Errorf("%w: %w", domain.ErrInvalidClinicDay, parseErr)
		}
		preds = append(preds, sq.Expr("clinic_day = ?::date", day))
	}
	if status != nil && strings.TrimSpace(*status) != "" {
		preds = append(preds, sq.Eq{"status": strings.TrimSpace(*status)})
	}

	listSQL, listArgs, err := psql.
		Select(
			"queue_entry_id", "patient_id", "clinic_day", "queue_number",
			"priority", "status", "called_by", "cancel_reason",
			"checked_in_at", "called_at", "cancelled_at", "marked_no_show_at",
			"specialist_referral_requested", "referral_specialty", "referral_requested_at",
			"last_escalated_from", "last_escalation_reason", "last_escalated_by", "last_escalated_at",
		).
		From("reception.queue_entries").
		Where(preds).
		OrderBy(
			"CASE priority WHEN 'emergency' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END",
			"checked_in_at ASC",
			"queue_number ASC",
			"queue_entry_id ASC",
		).
		Limit(lim).
		Offset(off).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build queue board SQL: %w", err)
	}
	countSQL, countArgs, err := psql.
		Select("COUNT(*)").
		From("reception.queue_entries").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build queue count SQL: %w", err)
	}

	var items []QueueBoardRow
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
		items = make([]QueueBoardRow, 0)
		for rows.Next() {
			var r QueueBoardRow
			var d time.Time
			if sErr := rows.Scan(
				&r.QueueEntryID, &r.PatientID, &d, &r.QueueNumber,
				&r.Priority, &r.Status, &r.CalledBy, &r.CancelReason,
				&r.CheckedInAt, &r.CalledAt, &r.CancelledAt, &r.MarkedNoShowAt,
				&r.SpecialistReferralRequested, &r.ReferralSpecialty, &r.ReferralRequestedAt,
				&r.LastEscalatedFrom, &r.LastEscalationReason, &r.LastEscalatedBy, &r.LastEscalatedAt,
			); sErr != nil {
				return sErr
			}
			r.ClinicDay = d.UTC().Format("2006-01-02")
			items = append(items, r)
		}
		return rows.Err()
	})
	return items, total, err
}

// GetCalledQueueEntry performs an exact indexed lookup for a called entry by caller and microsecond timestamp.
func (q *QueueQueries) GetCalledQueueEntry(ctx context.Context, clinicDay, calledBy string, calledAt time.Time) (QueueBoardRow, error) {
	var out QueueBoardRow
	var d time.Time
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var row pgx.Row
		if day := strings.TrimSpace(clinicDay); day != "" {
			if _, parseErr := time.Parse("2006-01-02", day); parseErr != nil {
				return fmt.Errorf("%w: %w", domain.ErrInvalidClinicDay, parseErr)
			}
			row = tx.QueryRow(txCtx, `
				SELECT queue_entry_id, patient_id, clinic_day, queue_number,
				       priority, status, called_by, cancel_reason,
				       checked_in_at, called_at, cancelled_at, marked_no_show_at,
				       specialist_referral_requested, referral_specialty, referral_requested_at,
				       last_escalated_from, last_escalation_reason, last_escalated_by, last_escalated_at
				FROM reception.queue_entries
				WHERE status = 'called' AND called_by = $1 AND called_at = $2 AND clinic_day = $3::date
				ORDER BY queue_entry_id ASC
				LIMIT 1
			`, calledBy, calledAt.UTC(), day)
		} else {
			row = tx.QueryRow(txCtx, `
				SELECT queue_entry_id, patient_id, clinic_day, queue_number,
				       priority, status, called_by, cancel_reason,
				       checked_in_at, called_at, cancelled_at, marked_no_show_at,
				       specialist_referral_requested, referral_specialty, referral_requested_at,
				       last_escalated_from, last_escalation_reason, last_escalated_by, last_escalated_at
				FROM reception.queue_entries
				WHERE status = 'called' AND called_by = $1 AND called_at = $2
				ORDER BY queue_entry_id ASC
				LIMIT 1
			`, calledBy, calledAt.UTC())
		}
		err := row.Scan(
			&out.QueueEntryID, &out.PatientID, &d, &out.QueueNumber,
			&out.Priority, &out.Status, &out.CalledBy, &out.CancelReason,
			&out.CheckedInAt, &out.CalledAt, &out.CancelledAt, &out.MarkedNoShowAt,
			&out.SpecialistReferralRequested, &out.ReferralSpecialty, &out.ReferralRequestedAt,
			&out.LastEscalatedFrom, &out.LastEscalationReason, &out.LastEscalatedBy, &out.LastEscalatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNoWaitingPatientInQueue
		}
		return err
	})
	if err == nil {
		out.ClinicDay = d.UTC().Format("2006-01-02")
	}
	return out, err
}
