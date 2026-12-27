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

// KioskLockoutPolicy dispatches RevokeKioskCredential when consecutive failed attempts reach 5.
type KioskLockoutPolicy struct {
	pool   *pgxpool.Pool
	codec  *persistence.EventCodec
	cmdBus *command.Bus
}

var _ consumer.Reactor = (*KioskLockoutPolicy)(nil)

// NewKioskLockoutPolicy constructs KioskLockoutPolicy.
func NewKioskLockoutPolicy(pool *pgxpool.Pool, codec *persistence.EventCodec, cmdBus *command.Bus) *KioskLockoutPolicy {
	return &KioskLockoutPolicy{pool: pool, codec: codec, cmdBus: cmdBus}
}

// Name returns the consumer handler name for KioskLockoutPolicy.
func (r *KioskLockoutPolicy) Name() string { return "KioskCredentialLockoutPolicy" }

// React evaluates the pure domain lockout policy and dispatches RevokeKioskCredential if triggered.
func (r *KioskLockoutPolicy) React(ctx context.Context, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches consumer.Reactor
	ev, err := r.codec.DecodeSingle(ctx, r.pool, pe)
	if err != nil {
		return fmt.Errorf("decode event for lockout policy: %w", err)
	}
	failed, ok := ev.(eventsv1.KioskCredentialVerificationFailed)
	if !ok {
		return nil
	}
	cmd := domain.KioskCredentialLockoutPolicy(failed)
	if cmd == nil {
		return nil
	}
	causCtx, err := cqrspostgres.ContextWithEventCausation(ctx, pe)
	if err != nil {
		causCtx = ctx
	}
	if err := r.cmdBus.Dispatch(causCtx, *cmd); err != nil && !command.IsRejected(err) {
		return err
	}
	return nil
}
