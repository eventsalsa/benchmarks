// Package projections implements inline cqrspostgres.Projection read models for consultations.
package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// CalledTicketsProjection maintains consultations.called_tickets inline within the write tx.
type CalledTicketsProjection struct {
	codec *persistence.EventCodec
}

// NewCalledTicketsProjection constructs a CalledTicketsProjection.
func NewCalledTicketsProjection(codec *persistence.EventCodec) *CalledTicketsProjection {
	return &CalledTicketsProjection{codec: codec}
}

// Name returns the projection name.
func (p *CalledTicketsProjection) Name() string {
	return "called_tickets"
}

// Handle inserts a called ticket row idempotently.
func (p *CalledTicketsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != domain.TicketEligibilityStreamType {
		return nil
	}
	decoded, err := p.codec.InnerCodec().Decode(ctx, persistence.FieldDep{DB: tx}, pe)
	if err != nil {
		return fmt.Errorf("decode called ticket event: %w", err)
	}
	ev, ok := decoded.(eventsv1.CalledTicketRecorded)
	if !ok {
		return nil
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO consultations.called_tickets (ticket_id, patient_id, queue_date, called_at, version)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (ticket_id) DO NOTHING
	`, ev.TicketID.String(), ev.PatientID.String(), ev.QueueDate, ev.CalledAt.UTC(), pe.StreamVersion)
	return err
}
