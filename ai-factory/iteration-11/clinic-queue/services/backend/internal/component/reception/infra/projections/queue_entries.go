package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// QueueEntriesProjection maintains reception.queue_entries inline in the write transaction.
type QueueEntriesProjection struct {
	codec  *persistence.EventCodec
	crypto *persistence.Crypto
}

// NewQueueEntriesProjection constructs QueueEntriesProjection.
func NewQueueEntriesProjection(codec *persistence.EventCodec, crypto *persistence.Crypto) *QueueEntriesProjection {
	return &QueueEntriesProjection{codec: codec, crypto: crypto}
}

// Name returns the projection name used by choreography tracing.
func (p *QueueEntriesProjection) Name() string { return "queue_entries" }

// Handle applies queue entry lifecycle events to reception.queue_entries.
func (p *QueueEntriesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "PatientCheckedIn", "PatientCalled", "QueueEntryCancelled", "QueueEntryMarkedNoShow", "QueueEntryCompleted":
	default:
		return nil
	}
	ev, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return fmt.Errorf("queue_entries projection decode: %w", err)
	}
	switch e := ev.(type) {
	case eventsv1.PatientCheckedIn:
		sessions := persistence.NewSessionCache(p.crypto.KeyStore, p.crypto.Env)
		defer sessions.Close()
		reasonEnc, err := p.crypto.EncryptBytes(ctx, tx, sessions, e.PatientID.String(), "reason_for_visit", e.ReasonForVisit)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.queue_entries (
				entry_id, patient_id, ticket_number, status, reason_for_visit_enc, version, checked_in_at
			) VALUES ($1, $2, $3, 'waiting', $4, $5, $6)
			ON CONFLICT (entry_id) DO UPDATE SET
				status = 'waiting',
				reason_for_visit_enc = EXCLUDED.reason_for_visit_enc,
				version = EXCLUDED.version
			WHERE reception.queue_entries.version < EXCLUDED.version
		`, e.EntryID, e.PatientID, e.TicketNumber, reasonEnc, pe.StreamVersion, e.CheckedInAt)
		return err

	case eventsv1.PatientCalled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = 'called', room = $2, called_at = $3, version = $4
			WHERE entry_id = $1 AND version < $4
		`, e.EntryID, e.Room, e.CalledAt, pe.StreamVersion)
		return err

	case eventsv1.QueueEntryCancelled:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = 'cancelled', cancellation_reason = $2, cancelled_at = $3, version = $4
			WHERE entry_id = $1 AND version < $4
		`, e.EntryID, e.Reason, e.CancelledAt, pe.StreamVersion)
		return err

	case eventsv1.QueueEntryMarkedNoShow:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = 'no_show', no_show_at = $2, version = $3
			WHERE entry_id = $1 AND version < $3
		`, e.EntryID, e.MarkedAt, pe.StreamVersion)
		return err

	case eventsv1.QueueEntryCompleted:
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET status = 'completed', completed_at = $2, version = $3
			WHERE entry_id = $1 AND version < $3
		`, e.EntryID, e.CompletedAt, pe.StreamVersion)
		return err
	}
	return nil
}

var _ cqrspostgres.Projection = (*QueueEntriesProjection)(nil)
