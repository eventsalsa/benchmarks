package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
)

// FollowUpsProjection updates reception.follow_ups inline inside the write tx.
func FollowUpsProjection(crypto *persistence.CryptoDeps, fc *persistence.Codec[*persistence.SessionCache]) cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		if pe.StreamType != persistence.StreamTypeFollowUp {
			return nil
		}
		sc := crypto.NewSessionCache(tx)
		defer sc.Close()

		ev, err := fc.Decode(ctx, sc, pe)
		if err != nil {
			return fmt.Errorf("follow_ups: decode %s: %w", pe.EventType, err)
		}

		switch e := ev.(type) {
		case v1.FollowUpScheduled:
			reasonEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, e.PatientID.String(), "fu.reason", []byte(e.Reason))
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO reception.follow_ups (
					follow_up_id, patient_id, scheduled_for, reason_enc, status, created_at, version
				) VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (follow_up_id) DO UPDATE SET
					reason_enc = EXCLUDED.reason_enc,
					scheduled_for = EXCLUDED.scheduled_for,
					status = EXCLUDED.status,
					version = EXCLUDED.version
				WHERE reception.follow_ups.version < EXCLUDED.version
			`, e.FollowUpID.String(), e.PatientID.String(), e.ScheduledFor, reasonEnc, string(domain.FollowUpStatusScheduled), e.CreatedAt, pe.StreamVersion)
			return err

		case v1.FollowUpCancelled:
			_, err = tx.Exec(ctx, `
				UPDATE reception.follow_ups
				SET status = $2, cancel_reason = $3, cancelled_at = $4, version = $5
				WHERE follow_up_id = $1 AND version < $5
			`, e.FollowUpID.String(), string(domain.FollowUpStatusCancelled), e.Reason, e.CancelledAt, pe.StreamVersion)
			return err
		}
		return nil
	})
}
