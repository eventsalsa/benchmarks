package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	qryv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
)

// QueueHandlers wires ClinicQueue command and query handlers.
type QueueHandlers struct {
	pool         *pgxpool.Pool
	queueRepo    *cqrspostgres.EventRepository[any]
	queueAdapter persistence.Adapter[domain.ClinicQueue, any]
}

// NewQueueHandlers constructs QueueHandlers.
func NewQueueHandlers(
	pool *pgxpool.Pool,
	queueRepo *cqrspostgres.EventRepository[any],
	queueAdapter persistence.Adapter[domain.ClinicQueue, any],
) *QueueHandlers {
	return &QueueHandlers{
		pool:         pool,
		queueRepo:    queueRepo,
		queueAdapter: queueAdapter,
	}
}

// HandleCheckInPatient locks the patient_profiles row to serialize against erasure, then checks in.
func (h *QueueHandlers) HandleCheckInPatient(ctx context.Context, cmd *cmdv1.CheckInPatient) error {
	ticketID, err := uuid.Parse(cmd.GetTicketId())
	if err != nil || ticketID == uuid.Nil() {
		return domain.ErrInvalidPatientDetails
	}
	patientID, err := uuid.Parse(cmd.GetPatientId())
	if err != nil || patientID == uuid.Nil() {
		return domain.ErrInvalidPatientDetails
	}
	checkedInAt := tsOrNow(cmd.GetCheckedInAt())
	queueDate := cmd.GetQueueDate()

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var erased bool
		patientExists := true
		qErr := tx.QueryRow(ctx, `
			SELECT erased FROM reception.patient_profiles WHERE patient_id = $1 FOR UPDATE
		`, patientID.String()).Scan(&erased)
		if errors.Is(qErr, pgx.ErrNoRows) {
			patientExists = false
		} else if qErr != nil {
			return fmt.Errorf("lock patient_profiles: %w", qErr)
		}

		events, ver, err := h.queueRepo.LoadTx(ctx, tx, queueDate)
		if err != nil {
			return fmt.Errorf("load queue stream: %w", err)
		}
		state := domain.InitialClinicQueue(queueDate)
		for _, ev := range events {
			state = domain.EvolveClinicQueue(state, ev)
		}
		newEvents, err := domain.DecideCheckInPatient(state, domain.CheckInPatient{
			QueueDate:     queueDate,
			TicketID:      ticketID,
			PatientID:     patientID,
			Priority:      cmd.GetPriority(),
			CheckedInAt:   checkedInAt,
			PatientExists: patientExists,
			PatientErased: erased,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		return h.queueRepo.AppendTx(ctx, tx, queueDate, ver, newEvents)
	})
}

// HandleCallNextPatient dispatches CallNextPatient through the snapshotted adapter.
func (h *QueueHandlers) HandleCallNextPatient(ctx context.Context, cmd *cmdv1.CallNextPatient) error {
	handler, err := persistence.NewCommandHandler(
		h.queueAdapter,
		func(c *cmdv1.CallNextPatient) string { return c.GetQueueDate() },
		func(state domain.ClinicQueue, c *cmdv1.CallNextPatient) ([]any, error) {
			return domain.DecideCallNextPatient(state, domain.CallNextPatient{
				QueueDate: c.GetQueueDate(),
				CalledAt:  tsOrNow(c.GetCalledAt()),
			})
		},
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleCancelTicket cancels a waiting or called ticket.
func (h *QueueHandlers) HandleCancelTicket(ctx context.Context, cmd *cmdv1.CancelTicket) error {
	tid, err := uuid.Parse(cmd.GetTicketId())
	if err != nil || tid == uuid.Nil() {
		return domain.ErrTicketNotFound
	}
	handler, err := persistence.NewCommandHandler(
		h.queueAdapter,
		func(c *cmdv1.CancelTicket) string { return c.GetQueueDate() },
		func(state domain.ClinicQueue, c *cmdv1.CancelTicket) ([]any, error) {
			return domain.DecideCancelTicket(state, domain.CancelTicket{
				QueueDate:   c.GetQueueDate(),
				TicketID:    tid,
				Reason:      c.GetReason(),
				CancelledAt: tsOrNow(c.GetCancelledAt()),
			})
		},
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleRecordNoShow marks a called ticket as no_show.
func (h *QueueHandlers) HandleRecordNoShow(ctx context.Context, cmd *cmdv1.RecordNoShow) error {
	tid, err := uuid.Parse(cmd.GetTicketId())
	if err != nil || tid == uuid.Nil() {
		return domain.ErrTicketNotFound
	}
	handler, err := persistence.NewCommandHandler(
		h.queueAdapter,
		func(c *cmdv1.RecordNoShow) string { return c.GetQueueDate() },
		func(state domain.ClinicQueue, c *cmdv1.RecordNoShow) ([]any, error) {
			return domain.DecideRecordNoShow(state, domain.RecordNoShow{
				QueueDate:  c.GetQueueDate(),
				TicketID:   tid,
				RecordedAt: tsOrNow(c.GetRecordedAt()),
			})
		},
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleGetQueueBoard returns the FIFO queue board for queue_date from reception.queue_board.
func (h *QueueHandlers) HandleGetQueueBoard(ctx context.Context, q *qryv1.GetQueueBoard) (*qryv1.QueueBoardView, error) {
	queueDate := q.GetQueueDate()
	view := &qryv1.QueueBoardView{
		QueueDate: queueDate,
		Tickets:   []*qryv1.QueueTicketView{},
	}
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT ticket_id, patient_id, sequence_number, priority, status, reason,
			       checked_in_at, called_at, cancelled_at, no_show_at
			FROM reception.queue_board
			WHERE queue_date = $1
			ORDER BY sequence_number ASC
		`, queueDate)
		if err != nil {
			return fmt.Errorf("query queue_board: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				ticketID    string
				patientID   string
				seq         int64
				priority    string
				status      string
				reason      string
				checkedInAt time.Time
				calledAt    *time.Time
				cancelledAt *time.Time
				noShowAt    *time.Time
			)
			if err := rows.Scan(&ticketID, &patientID, &seq, &priority, &status, &reason, &checkedInAt, &calledAt, &cancelledAt, &noShowAt); err != nil {
				return err
			}
			tv := &qryv1.QueueTicketView{
				TicketId:       ticketID,
				PatientId:      patientID,
				SequenceNumber: seq,
				Priority:       priority,
				Status:         status,
				Reason:         reason,
				CheckedInAt:    timestamppb.New(checkedInAt.UTC()),
			}
			if calledAt != nil {
				tv.CalledAt = timestamppb.New(calledAt.UTC())
			}
			if cancelledAt != nil {
				tv.CancelledAt = timestamppb.New(cancelledAt.UTC())
			}
			if noShowAt != nil {
				tv.NoShowAt = timestamppb.New(noShowAt.UTC())
			}
			view.Tickets = append(view.Tickets, tv)
		}
		return rows.Err()
	})
	return view, err
}

// HandleGetClinicianQueue returns waiting entries ordered by priority tier then FIFO sequence_number.
func (h *QueueHandlers) HandleGetClinicianQueue(ctx context.Context, q *qryv1.GetClinicianQueue) (*qryv1.ClinicianQueueView, error) {
	queueDate := q.GetQueueDate()
	view := &qryv1.ClinicianQueueView{
		QueueDate: queueDate,
		Entries:   []*qryv1.ClinicianQueueEntry{},
	}
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT queue_date, ticket_id, patient_id, sequence_number, priority, checked_in_at
			FROM reception.clinician_queue_view
			WHERE queue_date = $1
			ORDER BY priority_rank ASC, sequence_number ASC
		`, queueDate)
		if err != nil {
			return fmt.Errorf("query clinician_queue_view: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				rowDate     string
				ticketID    string
				patientID   string
				seq         int64
				priority    string
				checkedInAt time.Time
			)
			if err := rows.Scan(&rowDate, &ticketID, &patientID, &seq, &priority, &checkedInAt); err != nil {
				return err
			}
			view.Entries = append(view.Entries, &qryv1.ClinicianQueueEntry{
				QueueDate:      rowDate,
				TicketId:       ticketID,
				PatientId:      patientID,
				SequenceNumber: seq,
				Priority:       priority,
				CheckedInAt:    timestamppb.New(checkedInAt.UTC()),
			})
		}
		return rows.Err()
	})
	return view, err
}
