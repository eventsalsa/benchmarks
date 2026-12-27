package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// KioskErasurePolicy revokes all active kiosk credentials when a patient is erased.
type KioskErasurePolicy struct {
	pool   *pgxpool.Pool
	codec  *persistence.EventCodec
	cmdBus *command.Bus
}

var _ consumer.Reactor = (*KioskErasurePolicy)(nil)

// NewKioskErasurePolicy constructs KioskErasurePolicy.
func NewKioskErasurePolicy(pool *pgxpool.Pool, codec *persistence.EventCodec, cmdBus *command.Bus) *KioskErasurePolicy {
	return &KioskErasurePolicy{pool: pool, codec: codec, cmdBus: cmdBus}
}

// Name returns the consumer handler name for KioskErasurePolicy.
func (r *KioskErasurePolicy) Name() string { return "KioskCredentialErasurePolicy" }

// React queries active kiosk credentials for the erased patient and dispatches RevokeKioskCredential.
func (r *KioskErasurePolicy) React(ctx context.Context, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches consumer.Reactor
	ev, err := r.codec.DecodeSingle(ctx, r.pool, pe)
	if err != nil {
		return fmt.Errorf("decode event for erasure policy: %w", err)
	}
	erased, ok := ev.(eventsv1.PatientErased)
	if !ok {
		return nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT credential_id FROM reception.kiosk_credentials
		WHERE patient_id = $1 AND status = 'active'
	`, erased.PatientID)
	if err != nil {
		return fmt.Errorf("list active kiosk credentials: %w", err)
	}
	var credIDs []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			rows.Close()
			return scanErr
		}
		credIDs = append(credIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	cmds := domain.KioskCredentialErasurePolicy(erased, credIDs)
	causCtx, err := cqrspostgres.ContextWithEventCausation(ctx, pe)
	if err != nil {
		causCtx = ctx
	}
	for _, cmd := range cmds {
		if err := r.cmdBus.Dispatch(causCtx, cmd); err != nil && !command.IsRejected(err) {
			return err
		}
	}
	return nil
}
