package projections

import (
	"context"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	eventsv2 "clinicqueue.dev/backend/internal/component/reception/domain/events/v2"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

type QueueBoardProjection struct {
	codec *recpersistence.RedactedCodec
}

func NewQueueBoardProjection(codec *recpersistence.RedactedCodec) *QueueBoardProjection {
	return &QueueBoardProjection{codec: codec}
}

func (p *QueueBoardProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := decoded.(type) {
	case eventsv1.PatientCheckedIn:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.queue_board
				(queue_entry_id, patient_id, location_id, ticket_number, status, priority, checked_in_at, version)
			VALUES ($1, $2, $3, $4, 'Waiting', 'routine', $5, $6)
			ON CONFLICT (queue_entry_id) DO UPDATE
			SET patient_id = EXCLUDED.patient_id, location_id = EXCLUDED.location_id,
				ticket_number = EXCLUDED.ticket_number, status = 'Waiting', priority = 'routine',
				checked_in_at = EXCLUDED.checked_in_at, version = EXCLUDED.version
			WHERE reception.queue_board.version < EXCLUDED.version`,
			ev.QueueEntryID, ev.PatientID, ev.LocationID, ev.TicketNumber, ev.CheckedInAt, pe.StreamVersion)
		return err
	case eventsv2.PatientCalled:
		priority := ev.Priority
		if priority == "" {
			priority = domain.QueuePriorityRoutine
		}
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'Called', called_at = $2, priority = $3, version = $4
			WHERE queue_entry_id = $1 AND version < $4`,
			ev.QueueEntryID, ev.CalledAt, priority, pe.StreamVersion)
		return err
	case eventsv1.PatientCalled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'Called', called_at = $2, priority = 'routine', version = $3
			WHERE queue_entry_id = $1 AND version < $3`,
			ev.QueueEntryID, ev.CalledAt, pe.StreamVersion)
		return err
	case eventsv1.QueueEntryCancelled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'Cancelled', cancelled_at = $2, version = $3
			WHERE queue_entry_id = $1 AND version < $3`,
			ev.QueueEntryID, ev.CancelledAt, pe.StreamVersion)
		return err
	case eventsv1.QueueEntryMarkedNoShow:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'NoShow', no_show_at = $2, version = $3
			WHERE queue_entry_id = $1 AND version < $3`,
			ev.QueueEntryID, ev.MarkedAt, pe.StreamVersion)
		return err
	default:
		return nil
	}
}

var _ postgres.Projection = (*QueueBoardProjection)(nil)
