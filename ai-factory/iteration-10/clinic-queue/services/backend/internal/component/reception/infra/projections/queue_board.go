package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	v2 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v2"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
)

// QueueBoardProjection updates reception.queue_board inline inside the write tx.
func QueueBoardProjection(crypto *persistence.CryptoDeps, fc *persistence.Codec[*persistence.SessionCache]) cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		if pe.StreamType != persistence.StreamTypeQueueEntry {
			return nil
		}
		sc := crypto.NewSessionCache(tx)
		defer sc.Close()

		ev, err := fc.Decode(ctx, sc, pe)
		if err != nil {
			return fmt.Errorf("queue_board: decode %s: %w", pe.EventType, err)
		}

		switch e := ev.(type) {
		case v1.PatientCheckedIn:
			triageEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, e.PatientID.String(), "qb.triage_reason", []byte(e.TriageReason))
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO reception.queue_board (
					entry_id, patient_id, queue_number, triage_reason_enc, priority,
					status, checked_in_at, version
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (entry_id) DO UPDATE SET
					triage_reason_enc = EXCLUDED.triage_reason_enc,
					status = EXCLUDED.status,
					version = EXCLUDED.version
				WHERE reception.queue_board.version < EXCLUDED.version
			`, e.EntryID.String(), e.PatientID.String(), e.QueueNumber, triageEnc, e.Priority, string(domain.QueueStatusWaiting), e.CheckedInAt, pe.StreamVersion)
			return err

		case v2.PatientCalled:
			_, err = tx.Exec(ctx, `
				UPDATE reception.queue_board
				SET status = $2, room = $3, called_at = $4, version = $5
				WHERE entry_id = $1 AND version < $5
			`, e.EntryID.String(), string(domain.QueueStatusCalled), e.Room, e.CalledAt, pe.StreamVersion)
			return err

		case v1.QueueEntryCancelled:
			_, err = tx.Exec(ctx, `
				UPDATE reception.queue_board
				SET status = $2, cancel_reason = $3, version = $4
				WHERE entry_id = $1 AND version < $4
			`, e.EntryID.String(), string(domain.QueueStatusCancelled), e.Reason, pe.StreamVersion)
			return err

		case v1.PatientMarkedNoShow:
			_, err = tx.Exec(ctx, `
				UPDATE reception.queue_board
				SET status = $2, version = $3
				WHERE entry_id = $1 AND version < $3
			`, e.EntryID.String(), string(domain.QueueStatusNoShow), pe.StreamVersion)
			return err

		case v1.QueueEntryCompleted:
			_, err = tx.Exec(ctx, `
				UPDATE reception.queue_board
				SET status = $2, consultation_id = $3, completed_at = $4, version = $5
				WHERE entry_id = $1 AND version < $5
			`, e.EntryID.String(), string(domain.QueueStatusCompleted), e.ConsultationID.String(), e.CompletedAt, pe.StreamVersion)
			return err
		}
		return nil
	})
}
