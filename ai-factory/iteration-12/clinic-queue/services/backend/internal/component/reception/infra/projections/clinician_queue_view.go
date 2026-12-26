package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// ClinicianQueueViewProjection maintains reception.clinician_queue_view inline within the write tx.
// Contains zero personal data and only currently waiting entries ordered by priority then FIFO.
type ClinicianQueueViewProjection struct {
	codec *persistence.Codec[struct{}]
}

// NewClinicianQueueViewProjection constructs a ClinicianQueueViewProjection using the redacted (PII-free) codec.
func NewClinicianQueueViewProjection(redacted *persistence.Codec[struct{}]) *ClinicianQueueViewProjection {
	return &ClinicianQueueViewProjection{codec: redacted}
}

// Name returns the projection name.
func (p *ClinicianQueueViewProjection) Name() string {
	return "clinician_queue_view"
}

// Handle updates reception.clinician_queue_view idempotently from ClinicQueue events.
func (p *ClinicianQueueViewProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != domain.ClinicQueueStreamType {
		return nil
	}
	decoded, err := p.codec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("decode clinician queue event %s: %w", pe.EventType, err)
	}
	switch ev := decoded.(type) {
	case eventsv2.PatientCheckedIn:
		priority := ev.Priority
		if priority == "" {
			priority = domain.PriorityRoutine
		}
		rank := domain.PriorityRank(priority)
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.clinician_queue_view (
				queue_date, ticket_id, patient_id, sequence_number, priority, priority_rank, checked_in_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (queue_date, ticket_id) DO NOTHING
		`, ev.QueueDate, ev.TicketID.String(), ev.PatientID.String(), ev.SequenceNumber, priority, rank, ev.CheckedInAt.UTC())
		return err
	case eventsv1.PatientCalled:
		_, err = tx.Exec(ctx, `
			DELETE FROM reception.clinician_queue_view
			WHERE queue_date = $1 AND ticket_id = $2
		`, ev.QueueDate, ev.TicketID.String())
		return err
	case eventsv1.TicketCancelled:
		_, err = tx.Exec(ctx, `
			DELETE FROM reception.clinician_queue_view
			WHERE queue_date = $1 AND ticket_id = $2
		`, ev.QueueDate, ev.TicketID.String())
		return err
	case eventsv1.TicketNoShowRecorded:
		_, err = tx.Exec(ctx, `
			DELETE FROM reception.clinician_queue_view
			WHERE queue_date = $1 AND ticket_id = $2
		`, ev.QueueDate, ev.TicketID.String())
		return err
	default:
		return nil
	}
}
