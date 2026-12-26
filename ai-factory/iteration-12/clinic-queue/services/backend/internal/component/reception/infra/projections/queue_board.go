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

// QueueBoardProjection maintains reception.queue_board inline within the write tx (zero PII).
type QueueBoardProjection struct {
	codec *persistence.Codec[struct{}]
}

// NewQueueBoardProjection constructs a QueueBoardProjection using the redacted (PII-free) codec.
func NewQueueBoardProjection(redacted *persistence.Codec[struct{}]) *QueueBoardProjection {
	return &QueueBoardProjection{codec: redacted}
}

// Name returns the projection name.
func (p *QueueBoardProjection) Name() string {
	return "queue_board"
}

// Handle updates reception.queue_board idempotently from ClinicQueue events.
func (p *QueueBoardProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != domain.ClinicQueueStreamType {
		return nil
	}
	decoded, err := p.codec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("decode queue event %s: %w", pe.EventType, err)
	}
	switch ev := decoded.(type) {
	case eventsv2.PatientCheckedIn:
		priority := ev.Priority
		if priority == "" {
			priority = domain.PriorityRoutine
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.queue_board (
				queue_date, ticket_id, patient_id, sequence_number, priority, status, reason, checked_in_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, '', $7, $8)
			ON CONFLICT (queue_date, ticket_id) DO NOTHING
		`, ev.QueueDate, ev.TicketID.String(), ev.PatientID.String(), ev.SequenceNumber, priority, domain.TicketStatusWaiting, ev.CheckedInAt.UTC(), pe.StreamVersion)
		return err
	case eventsv1.PatientCalled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board SET status = $3, called_at = $4, version = $5
			WHERE queue_date = $1 AND ticket_id = $2 AND version < $5
		`, ev.QueueDate, ev.TicketID.String(), domain.TicketStatusCalled, ev.CalledAt.UTC(), pe.StreamVersion)
		return err
	case eventsv1.TicketCancelled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board SET status = $3, reason = $4, cancelled_at = $5, version = $6
			WHERE queue_date = $1 AND ticket_id = $2 AND version < $6
		`, ev.QueueDate, ev.TicketID.String(), domain.TicketStatusCancelled, ev.Reason, ev.CancelledAt.UTC(), pe.StreamVersion)
		return err
	case eventsv1.TicketNoShowRecorded:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board SET status = $3, no_show_at = $4, version = $5
			WHERE queue_date = $1 AND ticket_id = $2 AND version < $5
		`, ev.QueueDate, ev.TicketID.String(), domain.TicketStatusNoShow, ev.RecordedAt.UTC(), pe.StreamVersion)
		return err
	default:
		return nil
	}
}
