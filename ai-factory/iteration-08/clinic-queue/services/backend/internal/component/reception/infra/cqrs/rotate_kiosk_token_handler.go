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

// RotateKioskTokenHandler rotates the active reusable operational DEK.
type RotateKioskTokenHandler struct {
	DB          eventsalsaenc.TxBeginner
	KioskTokens *eventsalsaenc.EventRepository[v1.Event]
	Snapshots   *snapshot.Repository[domain.KioskTokenState]
	Keys        *persistence.Keys
}

// Handle executes RotateKioskToken in one explicit transaction.
func (h *RotateKioskTokenHandler) Handle(ctx context.Context, cmd pubcommands.RotateKioskToken) error {
	domainCmd := domain.RotateKioskToken{KioskID: cmd.KioskID, Token: cmd.Token, RotatedAt: cmd.RotatedAt}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := h.Snapshots.Load(ctx, tx, cmd.KioskID)
		if err != nil {
			return err
		}
		emitted, err := domain.DecideRotateKioskToken(loaded.State, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if _, err := h.Keys.Store.RotateKey(ctx, tx, persistence.KioskKeyScope, cmd.KioskID); err != nil {
			return err
		}
		if err := h.KioskTokens.AppendTx(ctx, tx, cmd.KioskID, loaded.StreamVersion, emitted); err != nil {
			return err
		}
		nextState := advanceKioskToken(loaded.State, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.KioskID, loaded.StreamVersion+int64(len(emitted)), nextState)
	})
}
