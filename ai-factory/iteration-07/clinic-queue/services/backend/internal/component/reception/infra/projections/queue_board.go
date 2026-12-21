package projections

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

type QueueBoard struct{}

var _ cqrspostgres.Projection = (*QueueBoard)(nil)

func NewQueueBoard() *QueueBoard { return &QueueBoard{} }

func (q *QueueBoard) Name() string { return "queue_board" }

type checkedInWire struct {
	EntryID     string `json:"entry_id"`
	PatientID   string `json:"patient_id"`
	Priority    string `json:"priority"`
	CheckedInAt string `json:"checked_in_at"`
}

type calledWire struct {
	EntryID  string `json:"entry_id"`
	Room     string `json:"room"`
	CalledAt string `json:"called_at"`
}

type cancelledWire struct {
	EntryID     string `json:"entry_id"`
	ReasonCode  string `json:"reason_code"`
	CancelledAt string `json:"cancelled_at"`
}

type noShowWire struct {
	EntryID  string `json:"entry_id"`
	MarkedAt string `json:"marked_at"`
}

func (q *QueueBoard) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "PatientCheckedIn":
		var wire checkedInWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO reception.queue_board (
				entry_id, patient_id, priority, status, checked_in_at, stream_version
			) VALUES ($1, $2, $3, 'waiting', $4, $5)
			ON CONFLICT (entry_id) DO UPDATE SET
				patient_id = EXCLUDED.patient_id,
				priority = EXCLUDED.priority,
				status = 'waiting',
				checked_in_at = EXCLUDED.checked_in_at,
				stream_version = EXCLUDED.stream_version
			WHERE EXCLUDED.stream_version > reception.queue_board.stream_version`,
			wire.EntryID, wire.PatientID, wire.Priority, wire.CheckedInAt, event.StreamVersion)
		return err
	case "PatientCalled":
		var wire calledWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'called', room = $2, called_at = $3, stream_version = $4
			WHERE entry_id = $1 AND stream_version < $4`,
			wire.EntryID, wire.Room, wire.CalledAt, event.StreamVersion)
		return err
	case "QueueEntryCancelled":
		var wire cancelledWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'cancelled', reason_code = $2, cancelled_at = $3, stream_version = $4
			WHERE entry_id = $1 AND stream_version < $4`,
			wire.EntryID, wire.ReasonCode, wire.CancelledAt, event.StreamVersion)
		return err
	case "PatientMarkedNoShow":
		var wire noShowWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE reception.queue_board
			SET status = 'no_show', marked_at = $2, stream_version = $3
			WHERE entry_id = $1 AND stream_version < $3`,
			wire.EntryID, wire.MarkedAt, event.StreamVersion)
		return err
	default:
		return nil
	}
}
