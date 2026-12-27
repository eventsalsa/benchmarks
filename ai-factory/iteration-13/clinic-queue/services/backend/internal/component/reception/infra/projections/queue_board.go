package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// QueueBoard maintains the inline, zero-PII reception.queue_board read model.
type QueueBoard struct {
	codec *persistence.EventCodec
}

var _ cqrspostgres.Projection = (*QueueBoard)(nil)

// NewQueueBoard constructs the queue_board inline projection.
func NewQueueBoard(codec *persistence.EventCodec) *QueueBoard {
	return &QueueBoard{codec: codec}
}

// Handle applies ClinicQueue events inline inside the write transaction.
func (p *QueueBoard) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches cqrspostgres.Projection
	ev, err := p.codec.DecodeSingle(ctx, tx, pe)
	if err != nil {
		return err
	}
	switch e := ev.(type) {
	case eventsv1.QueueEntryCheckedIn:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.queue_board (
				entry_id, queue_id, patient_id, ticket_number, priority, status, checked_in_at, stream_version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (entry_id) DO UPDATE SET
				ticket_number = EXCLUDED.ticket_number,
				priority = EXCLUDED.priority,
				status = EXCLUDED.status,
				stream_version = EXCLUDED.stream_version
			WHERE reception.queue_board.stream_version < EXCLUDED.stream_version
		`, e.EntryID, e.QueueID, e.PatientID, e.TicketNumber, e.Priority, domain.EntryStatusWaiting, e.CheckedInAt.UTC(), pe.StreamVersion)
	case eventsv1.QueueEntryPriorityEscalated:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET priority = $2, escalation_reason = $3, stream_version = $4
			WHERE entry_id = $1 AND stream_version < $4
		`, e.EntryID, e.NewPriority, e.Reason, pe.StreamVersion)
	case eventsv1.QueueEntryCalled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = $2, room_code = $3, called_at = $4, stream_version = $5
			WHERE entry_id = $1 AND stream_version < $5
		`, e.EntryID, domain.EntryStatusCalled, e.RoomCode, e.CalledAt.UTC(), pe.StreamVersion)
	case eventsv2.QueueEntryCalled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = $2, room_code = $3, called_at = $4, stream_version = $5
			WHERE entry_id = $1 AND stream_version < $5
		`, e.EntryID, domain.EntryStatusCalled, e.RoomCode, e.CalledAt.UTC(), pe.StreamVersion)
	case eventsv1.QueueEntryCancelled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = $2, closed_at = $3, stream_version = $4
			WHERE entry_id = $1 AND stream_version < $4
		`, e.EntryID, domain.EntryStatusCancelled, e.CancelledAt.UTC(), pe.StreamVersion)
	case eventsv1.QueueEntryMarkedNoShow:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = $2, closed_at = $3, stream_version = $4
			WHERE entry_id = $1 AND stream_version < $4
		`, e.EntryID, domain.EntryStatusNoShow, e.MarkedAt.UTC(), pe.StreamVersion)
	case eventsv1.QueueEntryCompleted:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = $2, closed_at = $3, stream_version = $4
			WHERE entry_id = $1 AND stream_version < $4
		`, e.EntryID, domain.EntryStatusCompleted, e.CompletedAt.UTC(), pe.StreamVersion)
	case eventsv2.QueueEntryCompleted:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = $2, referral_requested = $3, referral_specialty = $4, closed_at = $5, stream_version = $6
			WHERE entry_id = $1 AND stream_version < $6
		`, e.EntryID, domain.EntryStatusCompleted, e.ReferralRequested, e.ReferralSpecialty, e.CompletedAt.UTC(), pe.StreamVersion)
	default:
		return nil
	}
	if err != nil {
		return fmt.Errorf("project queue_board %s: %w", pe.EventType, err)
	}
	return nil
}
