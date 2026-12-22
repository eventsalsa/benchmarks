package cqrs

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
	"clinic-queue/backend/internal/component/reception/infra/persistence"
	pubcommands "clinic-queue/backend/internal/component/reception/public/commands"
)

// PurgeKioskTokenHandler deletes a reusable operational DEK without writing a tombstone.
type PurgeKioskTokenHandler struct {
	DB          eventsalsaenc.TxBeginner
	KioskTokens *eventsalsaenc.EventRepository[v1.Event]
	Snapshots   *snapshot.Repository[domain.KioskTokenState]
	Keys        *persistence.Keys
	Invalidator CacheInvalidator
}

// Handle executes PurgeKioskToken and invalidates the caching keyring strictly post-commit.
func (h *PurgeKioskTokenHandler) Handle(ctx context.Context, cmd pubcommands.PurgeKioskToken) error {
	domainCmd := domain.PurgeKioskToken{KioskID: cmd.KioskID, PurgedAt: cmd.PurgedAt}
	err := eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := h.Snapshots.Load(ctx, tx, cmd.KioskID)
		if err != nil {
			return err
		}
		emitted, err := domain.DecidePurgeKioskToken(loaded.State, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if err := h.Keys.Store.DeleteKeys(ctx, tx, persistence.KioskKeyScope, cmd.KioskID); err != nil {
			return err
		}
		if err := h.KioskTokens.AppendTx(ctx, tx, cmd.KioskID, loaded.StreamVersion, emitted); err != nil {
			return err
		}
		nextState := advanceKioskToken(loaded.State, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.KioskID, loaded.StreamVersion+int64(len(emitted)), nextState)
	})
	if err != nil {
		return err
	}
	h.Invalidator.Invalidate()
	return nil
}
