package cqrs

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/persistence"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/queries"
)

type TriageQueryHandlers struct {
	pool cqrspostgres.TxBeginner
	repo *persistence.TriageRepository
}

func NewTriageQueryHandlers(pool cqrspostgres.TxBeginner, repo *persistence.TriageRepository) *TriageQueryHandlers {
	return &TriageQueryHandlers{
		pool: pool,
		repo: repo,
	}
}

func (h *TriageQueryHandlers) GetTriageTicket(ctx context.Context, q queries.GetTriageTicket) (queries.TriageTicketView, error) {
	var view queries.TriageTicketView
	ticketID := strings.TrimSpace(q.TicketID)
	if ticketID == "" {
		return view, queries.ErrTicketNotFound
	}

	err := cqrspostgres.InReadTx(ctx, h.pool, func(txCtx context.Context, tx pgx.Tx) error {
		var assessedAt pgtype.Timestamptz
		err := tx.QueryRow(txCtx, `
			SELECT ticket_id, patient_id, patient_name, complaint, checked_in_at,
			       status, contact_erased, priority, heart_rate_bpm, temperature_c10, assessed_by, assessed_at
			FROM triage_queue
			WHERE ticket_id = $1
		`, ticketID).Scan(
			&view.TicketID,
			&view.PatientID,
			&view.PatientName,
			&view.Complaint,
			&view.CheckedInAt,
			&view.Status,
			&view.ContactErased,
			&view.Priority,
			&view.HeartRateBPM,
			&view.TemperatureC10,
			&view.AssessedBy,
			&assessedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return queries.ErrTicketNotFound
		}
		if err != nil {
			return fmt.Errorf("load triage ticket %q: %w", ticketID, err)
		}
		if assessedAt.Valid {
			t := assessedAt.Time
			view.AssessedAt = &t
		}

		state, err := h.repo.GetTicketStream(txCtx, tx, ticketID)
		if err != nil {
			return fmt.Errorf("replay triage ticket %q: %w", ticketID, err)
		}
		view.ContactPhone = state.ContactPhone
		return nil
	})
	return view, err
}

func (h *TriageQueryHandlers) ListTriageQueue(ctx context.Context, _ queries.ListTriageQueue) ([]queries.TriageQueueItem, error) {
	items := make([]queries.TriageQueueItem, 0)

	err := cqrspostgres.InReadTx(ctx, h.pool, func(txCtx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(txCtx, `
			SELECT ticket_id, patient_id, patient_name, complaint, checked_in_at,
			       status, contact_erased, priority, heart_rate_bpm, temperature_c10, assessed_by, assessed_at
			FROM triage_queue
			ORDER BY checked_in_at ASC, ticket_id ASC
		`)
		if err != nil {
			return fmt.Errorf("list triage queue: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var item queries.TriageQueueItem
			var assessedAt pgtype.Timestamptz
			if err := rows.Scan(
				&item.TicketID,
				&item.PatientID,
				&item.PatientName,
				&item.Complaint,
				&item.CheckedInAt,
				&item.Status,
				&item.ContactErased,
				&item.Priority,
				&item.HeartRateBPM,
				&item.TemperatureC10,
				&item.AssessedBy,
				&assessedAt,
			); err != nil {
				return fmt.Errorf("scan triage queue item: %w", err)
			}
			if assessedAt.Valid {
				t := assessedAt.Time
				item.AssessedAt = &t
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	return items, err
}

func RegisterQueryHandlers(bus *query.Bus, pool cqrspostgres.TxBeginner, repo *persistence.TriageRepository) error {
	handlers := NewTriageQueryHandlers(pool, repo)
	if err := query.Register[queries.GetTriageTicket, queries.TriageTicketView](
		bus,
		query.Func[queries.GetTriageTicket, queries.TriageTicketView](handlers.GetTriageTicket),
	); err != nil {
		return err
	}
	return query.Register[queries.ListTriageQueue, []queries.TriageQueueItem](
		bus,
		query.Func[queries.ListTriageQueue, []queries.TriageQueueItem](handlers.ListTriageQueue),
	)
}
