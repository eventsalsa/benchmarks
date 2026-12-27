package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
)

// QueueAdapterWrapper optionally decorates a QueueEntry persistence.Adapter (e.g. observability/tracing).
type QueueAdapterWrapper func(persistence.Adapter[domain.QueueEntry, any]) persistence.Adapter[domain.QueueEntry, any]

// QueueStore executes state-based QueueEntry commands inside explicit transactions
// through real persistence.Adapter seams.
type QueueStore struct {
	rwDB        schemaiso.TxBeginner
	outbox      OutboxWriter
	wrapAdapter QueueAdapterWrapper
}

// NewQueueStore constructs a QueueStore.
func NewQueueStore(rwDB schemaiso.TxBeginner, outbox OutboxWriter, wrappers ...QueueAdapterWrapper) *QueueStore {
	var wrap QueueAdapterWrapper
	if len(wrappers) > 0 {
		wrap = wrappers[0]
	}
	return &QueueStore{rwDB: rwDB, outbox: outbox, wrapAdapter: wrap}
}

func (s *QueueStore) wrap(a persistence.Adapter[domain.QueueEntry, any]) persistence.Adapter[domain.QueueEntry, any] {
	if s.wrapAdapter != nil {
		return s.wrapAdapter(a)
	}
	return a
}

// CheckInCommand carries raw external input for transactional patient lookup + number allocation.
type CheckInCommand struct {
	QueueEntryID string
	PatientID    string
	ClinicDay    string
	Priority     string
	CheckedInAt  time.Time
	IsKiosk      bool
}

// CallNextCommand selects the next waiting entry using FOR UPDATE SKIP LOCKED.
type CallNextCommand struct {
	ClinicDay string
	CalledBy  string
	CalledAt  time.Time
}

// Adapter returns a persistence.Adapter[domain.QueueEntry, any] for Escalate / Cancel / NoShow / Referral commands.
func (s *QueueStore) Adapter() persistence.Adapter[domain.QueueEntry, any] {
	return s.wrap(persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.QueueEntry) ([]any, error)) error {
		return schemaiso.InTx(ctx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, loadErr := loadQueueEntryForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				state, ver = domain.InitialQueueEntry(id), 0
			} else if loadErr != nil {
				return loadErr
			}
			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			for _, ev := range emitted {
				if err := s.applyQueueEventTx(txCtx, tx, ver, ev); err != nil {
					return err
				}
			}
			return nil
		})
	}))
}

// CheckIn executes patient locking, active-entry checking, queue number allocation, and insert
// inside one explicit tx routed through the store's persistence.Adapter seam.
func (s *QueueStore) CheckIn(ctx context.Context, cmd CheckInCommand) error {
	clinicDay := strings.TrimSpace(cmd.ClinicDay)
	if clinicDay == "" {
		clinicDay = cmd.CheckedInAt.UTC().Format("2006-01-02")
	}

	var exists, erased, hasActive bool
	var queueNumber int64 = 1

	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, id string, decide func(domain.QueueEntry) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var status string
			err := tx.QueryRow(txCtx, `
				SELECT status FROM reception.patients WHERE patient_id = $1 FOR UPDATE
			`, cmd.PatientID).Scan(&status)
			exists = true
			erased = false
			if errors.Is(err, pgx.ErrNoRows) {
				exists = false
			} else if err != nil {
				return err
			} else {
				erased = domain.PatientStatus(status) == domain.PatientStatusErased
			}

			hasActive = false
			if exists && !erased {
				var dummy string
				chkErr := tx.QueryRow(txCtx, `
					SELECT queue_entry_id FROM reception.queue_entries
					WHERE patient_id = $1 AND status IN ('waiting', 'called')
					LIMIT 1
				`, cmd.PatientID).Scan(&dummy)
				if chkErr == nil {
					hasActive = true
				} else if !errors.Is(chkErr, pgx.ErrNoRows) {
					return chkErr
				}
			}

			if _, parseErr := time.Parse("2006-01-02", clinicDay); parseErr != nil {
				return domain.ErrInvalidClinicDay
			}

			if exists && !erased && !hasActive {
				err = tx.QueryRow(txCtx, `
					INSERT INTO reception.queue_day_counters (clinic_day, last_number)
					VALUES ($1::date, 1)
					ON CONFLICT (clinic_day)
					DO UPDATE SET last_number = reception.queue_day_counters.last_number + 1
					RETURNING last_number
				`, clinicDay).Scan(&queueNumber)
				if err != nil {
					return err
				}
			}

			emitted, decErr := decide(domain.InitialQueueEntry(id))
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			for _, ev := range emitted {
				if err := s.applyQueueEventTx(txCtx, tx, 0, ev); err != nil {
					return err
				}
			}
			return nil
		})
	}))

	h, err := persistence.NewCommandHandler(
		adapter,
		func(c domain.QueueEntry) string { return c.QueueEntryID },
		func(st domain.QueueEntry, _ domain.QueueEntry) ([]any, error) {
			return domain.DecideCheckInPatient(st, domain.CheckInPatient{
				QueueEntryID:     cmd.QueueEntryID,
				PatientID:        cmd.PatientID,
				ClinicDay:        clinicDay,
				QueueNumber:      queueNumber,
				Priority:         cmd.Priority,
				CheckedInAt:      cmd.CheckedInAt,
				PatientExists:    exists,
				PatientErased:    erased,
				HasActiveInQueue: hasActive,
				IsKiosk:          cmd.IsKiosk,
			})
		},
	)
	if err != nil {
		return err
	}
	return h.Handle(ctx, domain.QueueEntry{QueueEntryID: cmd.QueueEntryID})
}

// CallNext selects the highest-priority waiting entry (emergency > urgent > normal/standard)
// with FOR UPDATE SKIP LOCKED and dual-publishes PatientCalled v1+v2 atomically inside one tx
// routed through the store's persistence.Adapter seam.
func (s *QueueStore) CallNext(ctx context.Context, cmd CallNextCommand) (string, error) {
	day := strings.TrimSpace(cmd.ClinicDay)
	if day != "" {
		if _, err := time.Parse("2006-01-02", day); err != nil {
			return "", domain.ErrInvalidClinicDay
		}
	}

	var selectedID string
	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, _ string, decide func(domain.QueueEntry) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var (
				entry      domain.QueueEntry
				statusStr  string
				prioStr    string
				clinicDate time.Time
				ver        int64
				row        pgx.Row
			)
			if day != "" {
				row = tx.QueryRow(txCtx, `
					SELECT queue_entry_id, patient_id, clinic_day, queue_number, priority, status,
					       called_by, cancel_reason, checked_in_at, called_at, cancelled_at, marked_no_show_at,
					       specialist_referral_requested, referral_specialty, referral_requested_at, referral_consultation_id,
					       last_escalated_from, last_escalation_reason, last_escalated_by, last_escalated_at, version
					FROM reception.queue_entries
					WHERE status = 'waiting' AND clinic_day = $1::date
					ORDER BY CASE priority WHEN 'emergency' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END, checked_in_at ASC, queue_number ASC
					LIMIT 1
					FOR UPDATE SKIP LOCKED
				`, day)
			} else {
				row = tx.QueryRow(txCtx, `
					SELECT queue_entry_id, patient_id, clinic_day, queue_number, priority, status,
					       called_by, cancel_reason, checked_in_at, called_at, cancelled_at, marked_no_show_at,
					       specialist_referral_requested, referral_specialty, referral_requested_at, referral_consultation_id,
					       last_escalated_from, last_escalation_reason, last_escalated_by, last_escalated_at, version
					FROM reception.queue_entries
					WHERE status = 'waiting'
					ORDER BY CASE priority WHEN 'emergency' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END, checked_in_at ASC, queue_number ASC
					LIMIT 1
					FOR UPDATE SKIP LOCKED
				`)
			}
			err := row.Scan(
				&entry.QueueEntryID, &entry.PatientID, &clinicDate, &entry.QueueNumber,
				&prioStr, &statusStr, &entry.CalledBy, &entry.CancelReason,
				&entry.CheckedInAt, &entry.CalledAt, &entry.CancelledAt, &entry.MarkedNoShowAt,
				&entry.SpecialistReferralRequested, &entry.ReferralSpecialty, &entry.ReferralRequestedAt, &entry.ReferralConsultationID,
				&entry.LastEscalatedFrom, &entry.LastEscalationReason, &entry.LastEscalatedBy, &entry.LastEscalatedAt,
				&ver,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNoWaitingPatientInQueue
			}
			if err != nil {
				return err
			}
			entry.ClinicDay = clinicDate.UTC().Format("2006-01-02")
			entry.Priority = domain.QueuePriority(prioStr)
			entry.Status = domain.QueueStatus(statusStr)

			emitted, decErr := decide(entry)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			selectedID = entry.QueueEntryID
			for _, ev := range emitted {
				if err := s.applyQueueEventTx(txCtx, tx, ver, ev); err != nil {
					return err
				}
			}
			return nil
		})
	}))

	h, err := persistence.NewCommandHandler(
		adapter,
		func(domain.CallNextPatient) string { return "next" },
		domain.DecideCallNextPatient,
	)
	if err != nil {
		return "", err
	}
	err = h.Handle(ctx, domain.CallNextPatient{
		CalledBy: cmd.CalledBy,
		CalledAt: cmd.CalledAt,
	})
	return selectedID, err
}

func loadQueueEntryForUpdate(ctx context.Context, tx pgx.Tx, queueEntryID string) (domain.QueueEntry, int64, error) {
	var (
		entry      domain.QueueEntry
		statusStr  string
		prioStr    string
		clinicDate time.Time
		ver        int64
	)
	err := tx.QueryRow(ctx, `
		SELECT queue_entry_id, patient_id, clinic_day, queue_number, priority, status,
		       called_by, cancel_reason, checked_in_at, called_at, cancelled_at, marked_no_show_at,
		       specialist_referral_requested, referral_specialty, referral_requested_at, referral_consultation_id,
		       last_escalated_from, last_escalation_reason, last_escalated_by, last_escalated_at, version
		FROM reception.queue_entries
		WHERE queue_entry_id = $1
		FOR UPDATE
	`, queueEntryID).Scan(
		&entry.QueueEntryID, &entry.PatientID, &clinicDate, &entry.QueueNumber,
		&prioStr, &statusStr, &entry.CalledBy, &entry.CancelReason,
		&entry.CheckedInAt, &entry.CalledAt, &entry.CancelledAt, &entry.MarkedNoShowAt,
		&entry.SpecialistReferralRequested, &entry.ReferralSpecialty, &entry.ReferralRequestedAt, &entry.ReferralConsultationID,
		&entry.LastEscalatedFrom, &entry.LastEscalationReason, &entry.LastEscalatedBy, &entry.LastEscalatedAt,
		&ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.QueueEntry{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.QueueEntry{}, 0, err
	}
	entry.ClinicDay = clinicDate.UTC().Format("2006-01-02")
	entry.Priority = domain.QueuePriority(prioStr)
	entry.Status = domain.QueueStatus(statusStr)
	return entry, ver, nil
}

func (s *QueueStore) applyQueueEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, ev any) error {
	switch e := ev.(type) {
	case eventsv1.PatientCheckedIn:
		_, err := tx.Exec(ctx, `
			INSERT INTO reception.queue_entries (
				queue_entry_id, patient_id, clinic_day, queue_number, priority, status, checked_in_at, version
			) VALUES ($1, $2, $3::date, $4, $5, $6, $7, 1)
		`, e.QueueEntryID, e.PatientID, e.ClinicDay, e.QueueNumber, e.Priority, string(domain.QueueStatusWaiting), e.CheckedInAt.UTC())
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				if pgErr.ConstraintName == "idx_queue_entries_active_patient" {
					return domain.ErrPatientAlreadyActiveInQueue
				}
				return persistence.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	case eventsv1.QueueEntryPriorityEscalated:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET priority = $2,
			    last_escalated_from = $3,
			    last_escalation_reason = $4,
			    last_escalated_by = $5,
			    last_escalated_at = $6,
			    version = version + 1
			WHERE queue_entry_id = $1 AND version = $7
		`, e.QueueEntryID, e.NewPriority, e.PreviousPriority, e.Reason, e.EscalatedBy, e.EscalatedAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.queue_priority_escalations (
				escalation_id, queue_entry_id, patient_id, previous_priority, new_priority, reason, escalated_by, escalated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, uuid.NewString(), e.QueueEntryID, e.PatientID, e.PreviousPriority, e.NewPriority, e.Reason, e.EscalatedBy, e.EscalatedAt.UTC())
		return err
	case eventsv2.PatientCalled:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = $2, called_by = $3, called_at = $4, version = version + 1
			WHERE queue_entry_id = $1 AND version = $5
		`, e.QueueEntryID, string(domain.QueueStatusCalled), e.CalledBy, e.CalledAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		if err := s.outbox.PublishPatientCalledV2(ctx, tx, e.QueueEntryID, e.PatientID, e.CalledBy, e.CalledAt.UTC(), e.Priority); err != nil {
			return err
		}
		return s.outbox.PublishPatientCalledV1(ctx, tx, e.QueueEntryID, e.PatientID, e.CalledBy, e.CalledAt.UTC())
	case eventsv1.PatientCalled:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = $2, called_by = $3, called_at = $4, version = version + 1
			WHERE queue_entry_id = $1 AND version = $5
		`, e.QueueEntryID, string(domain.QueueStatusCalled), e.CalledBy, e.CalledAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		if err := s.outbox.PublishPatientCalledV2(ctx, tx, e.QueueEntryID, e.PatientID, e.CalledBy, e.CalledAt.UTC(), string(domain.PriorityNormal)); err != nil {
			return err
		}
		return s.outbox.PublishPatientCalledV1(ctx, tx, e.QueueEntryID, e.PatientID, e.CalledBy, e.CalledAt.UTC())
	case eventsv1.QueueEntryCancelled:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = $2, cancel_reason = $3, cancelled_at = $4, version = version + 1
			WHERE queue_entry_id = $1 AND version = $5
		`, e.QueueEntryID, string(domain.QueueStatusCancelled), e.Reason, e.CancelledAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	case eventsv1.QueueEntryMarkedNoShow:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = $2, marked_no_show_at = $3, version = version + 1
			WHERE queue_entry_id = $1 AND version = $4
		`, e.QueueEntryID, string(domain.QueueStatusNoShow), e.MarkedAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	case eventsv1.SpecialistReferralRecorded:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET specialist_referral_requested = TRUE,
			    referral_specialty = $2,
			    referral_requested_at = $3,
			    referral_consultation_id = $4,
			    version = version + 1
			WHERE queue_entry_id = $1 AND version = $5
		`, e.QueueEntryID, e.ReferralSpecialty, e.RequestedAt.UTC(), e.ConsultationID, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	default:
		return fmt.Errorf("unexpected queue event type %T", ev)
	}
}
