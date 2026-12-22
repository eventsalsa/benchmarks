package persistence

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// QueueEntryProjection updates the reception queue directory inline.
type QueueEntryProjection struct {
	keys *Keys
}

// NewQueueEntryProjection constructs the queue entry read-model projection.
func NewQueueEntryProjection(keys *Keys) *QueueEntryProjection {
	return &QueueEntryProjection{keys: keys}
}

// Handle applies one queue-entry-stream event inside the write transaction.
func (p *QueueEntryProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoder, err := NewEventDecoder(p.keys, tx)
	if err != nil {
		return err
	}
	defer decoder.Close()
	event, err := decoder.Decode(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := event.(type) {
	case v1.PatientCheckedIn:
		return p.onCheckedIn(ctx, tx, pe, ev)
	case v1.PatientCalled:
		return p.onCalled(ctx, tx, pe, ev)
	case v1.CheckInCancelled:
		return p.onCancelled(ctx, tx, pe, ev)
	case v1.PatientMarkedNoShow:
		return p.onNoShow(ctx, tx, pe, ev)
	case v1.PatientErased:
		return p.onPatientErased(ctx, tx, ev)
	default:
		return nil
	}
}

func (p *QueueEntryProjection) onCheckedIn(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.PatientCheckedIn,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	displayName, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_display_name", ev.DisplayName)
	if err != nil {
		return err
	}
	reason, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_reason", ev.Reason)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO reception.queue_entries (queue_entry_id, patient_id, display_name_cipher, reason_cipher, room, status, version, updated_at)
VALUES ($1, $2, $3, $4, '', 'checked_in', $5, NOW())
ON CONFLICT (queue_entry_id) DO UPDATE SET
    patient_id = EXCLUDED.patient_id,
    display_name_cipher = EXCLUDED.display_name_cipher,
    reason_cipher = EXCLUDED.reason_cipher,
    room = '',
    status = EXCLUDED.status,
    version = EXCLUDED.version,
    updated_at = NOW()
WHERE queue_entries.version < EXCLUDED.version`,
		ev.QueueEntryID, ev.PatientID, displayName, reason, pe.StreamVersion,
	)
	return err
}

func (p *QueueEntryProjection) onCalled(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.PatientCalled,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	displayName, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_display_name", ev.DisplayName)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
UPDATE reception.queue_entries
SET display_name_cipher = $2, room = $3, status = 'called', version = $4, updated_at = NOW()
WHERE queue_entry_id = $1 AND version < $4`,
		ev.QueueEntryID, displayName, ev.Room, pe.StreamVersion,
	)
	return err
}

func (p *QueueEntryProjection) onCancelled(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.CheckInCancelled,
) error {
	_, err := tx.Exec(ctx, `
UPDATE reception.queue_entries
SET status = 'cancelled', version = $2, updated_at = NOW()
WHERE queue_entry_id = $1 AND version < $2`,
		ev.QueueEntryID, pe.StreamVersion,
	)
	return err
}

func (p *QueueEntryProjection) onNoShow(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.PatientMarkedNoShow,
) error {
	_, err := tx.Exec(ctx, `
UPDATE reception.queue_entries
SET status = 'no_show', version = $2, updated_at = NOW()
WHERE queue_entry_id = $1 AND version < $2`,
		ev.QueueEntryID, pe.StreamVersion,
	)
	return err
}

func (p *QueueEntryProjection) onPatientErased(
	ctx context.Context,
	tx pgx.Tx,
	ev v1.PatientErased,
) error {
	_, err := tx.Exec(ctx, `
UPDATE reception.queue_entries
SET display_name_cipher = '', reason_cipher = '', room = '', status = 'erased', updated_at = NOW()
WHERE patient_id = $1`,
		ev.PatientID,
	)
	return err
}

var _ eventsalsaenc.Projection = (*QueueEntryProjection)(nil)
