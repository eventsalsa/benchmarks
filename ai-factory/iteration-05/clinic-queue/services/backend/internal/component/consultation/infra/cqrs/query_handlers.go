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

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/queries"
)

type ConsultationQueryHandlers struct {
	pool cqrspostgres.TxBeginner
}

func NewConsultationQueryHandlers(pool cqrspostgres.TxBeginner) *ConsultationQueryHandlers {
	return &ConsultationQueryHandlers{pool: pool}
}

func (h *ConsultationQueryHandlers) GetConsultation(ctx context.Context, q queries.GetConsultation) (queries.ConsultationView, error) {
	var view queries.ConsultationView
	consultationID := strings.TrimSpace(q.ConsultationID)
	if consultationID == "" {
		return view, queries.ErrConsultationNotFound
	}

	err := cqrspostgres.InReadTx(ctx, h.pool, func(txCtx context.Context, tx pgx.Tx) error {
		var completedAt pgtype.Timestamptz
		err := tx.QueryRow(txCtx, `
			SELECT consultation_id, ticket_id, patient_id, priority, started_at,
			       status, assigned_physician_id, physician_id, disposition, completed_at
			FROM consultations
			WHERE consultation_id = $1
		`, consultationID).Scan(
			&view.ConsultationID,
			&view.TicketID,
			&view.PatientID,
			&view.Priority,
			&view.StartedAt,
			&view.Status,
			&view.AssignedPhysicianID,
			&view.PhysicianID,
			&view.Disposition,
			&completedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return queries.ErrConsultationNotFound
		}
		if err != nil {
			return fmt.Errorf("load consultation %q: %w", consultationID, err)
		}
		if completedAt.Valid {
			t := completedAt.Time
			view.CompletedAt = &t
		}
		return nil
	})
	return view, err
}

func RegisterQueryHandlers(bus *query.Bus, pool cqrspostgres.TxBeginner) error {
	handlers := NewConsultationQueryHandlers(pool)
	return query.Register[queries.GetConsultation, queries.ConsultationView](
		bus,
		query.Func[queries.GetConsultation, queries.ConsultationView](handlers.GetConsultation),
	)
}
