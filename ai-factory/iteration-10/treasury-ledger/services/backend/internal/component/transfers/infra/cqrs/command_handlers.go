package cqrs

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/kek"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

type TransferHandlers struct {
	pool           *pgxpool.Pool
	repo           *cqrspostgres.EventRepository[any]
	adapter        persistence.Adapter[domain.Transfer, any]
	snapStore      *snapshotpostgres.Store
	keyStore       *encpostgres.Store
	cachingKeyring *kek.CachingKeyring
}

func NewTransferHandlers(
	pool *pgxpool.Pool,
	repo *cqrspostgres.EventRepository[any],
	adapter persistence.Adapter[domain.Transfer, any],
	snapStore *snapshotpostgres.Store,
	keyStore *encpostgres.Store,
	cachingKeyring *kek.CachingKeyring,
) *TransferHandlers {
	return &TransferHandlers{
		pool:           pool,
		repo:           repo,
		adapter:        adapter,
		snapStore:      snapStore,
		keyStore:       keyStore,
		cachingKeyring: cachingKeyring,
	}
}

type cmdFunc[C any] func(ctx context.Context, cmd C) error

func (f cmdFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

func RegisterCommandHandlers(bus *command.Bus, h *TransferHandlers) error {
	if err := command.Register(bus, cmdFunc[cmdv1.InitiateTransfer](h.handleInitiateTransfer)); err != nil {
		return err
	}
	subH, err := persistence.NewCommandHandler(h.adapter, func(c cmdv1.MarkTransferSubmitted) string { return c.TransferID }, adaptMarkSubmitted)
	if err != nil {
		return err
	}
	if err := command.Register(bus, subH); err != nil {
		return err
	}
	cancelH, err := persistence.NewCommandHandler(h.adapter, func(c cmdv1.CancelTransfer) string { return c.TransferID }, adaptCancel)
	if err != nil {
		return err
	}
	if err := command.Register(bus, cancelH); err != nil {
		return err
	}
	settleH, err := persistence.NewCommandHandler(h.adapter, func(c cmdv1.RecordProviderSettlement) string { return c.TransferID }, adaptRecordSettlement)
	if err != nil {
		return err
	}
	if err := command.Register(bus, settleH); err != nil {
		return err
	}
	failH, err := persistence.NewCommandHandler(h.adapter, func(c cmdv1.RecordProviderFailure) string { return c.TransferID }, adaptRecordFailure)
	if err != nil {
		return err
	}
	if err := command.Register(bus, failH); err != nil {
		return err
	}
	notifyH, err := persistence.NewCommandHandler(h.adapter, func(c cmdv1.NotifyCustomerOfSettlement) string { return c.TransferID }, adaptNotifySettlement)
	if err != nil {
		return err
	}
	if err := command.Register(bus, notifyH); err != nil {
		return err
	}
	return command.Register(bus, cmdFunc[cmdv1.EraseTransferBankingDetails](h.handleEraseTransferBankingDetails))
}

func (h *TransferHandlers) handleInitiateTransfer(ctx context.Context, cmd cmdv1.InitiateTransfer) error {
	tid, err := uuid.Parse(strings.TrimSpace(cmd.TransferID))
	if err != nil {
		return domain.ErrInvalidTransferInput
	}
	cid, err := uuid.Parse(strings.TrimSpace(cmd.CustomerID))
	if err != nil {
		return domain.ErrInvalidTransferInput
	}
	initiatedAt := cmd.InitiatedAt
	if initiatedAt.IsZero() {
		initiatedAt = time.Now().UTC()
	}

	dcmd := domain.InitiateTransfer{
		TransferID:               tid,
		CustomerID:               cid,
		SourceAccountID:          cmd.SourceAccountID,
		DestinationAccountID:     cmd.DestinationAccountID,
		AmountMinor:              cmd.AmountMinor,
		Currency:                 cmd.Currency,
		BeneficiaryName:          cmd.BeneficiaryName,
		BeneficiaryAccountNumber: cmd.BeneficiaryAccountNumber,
		BeneficiaryRoutingNumber: cmd.BeneficiaryRoutingNumber,
		IdempotencyKey:           cmd.IdempotencyKey,
		InitiatedAt:              initiatedAt,
	}

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := tid.String()
		// Serialize concurrent InitiateTransfer attempts targeting the same transfer_id
		// so the loser observes the committed TransferInitiated event and returns an
		// idempotent no-op (same idempotency_key) or 409 conflict (different idempotency_key)
		// instead of racing on CreateKey / stream_heads.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "transfer:"+streamID); err != nil {
			return fmt.Errorf("lock transfer initiation: %w", err)
		}
		events, version, err := h.repo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load transfer stream: %w", err)
		}
		state := domain.InitialTransfer(streamID)
		for _, ev := range events {
			state = domain.EvolveTransfer(state, ev)
		}
		newEvents, err := domain.DecideInitiateTransfer(state, dcmd)
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}

		// Cross-aggregate idempotency key uniqueness enforced inside the write tx.
		// ON CONFLICT DO NOTHING keeps the transaction healthy so we can inspect ownership on races.
		tag, err := tx.Exec(ctx, `
			INSERT INTO transfers.transfer_idempotency_keys (idempotency_key, transfer_id, created_at)
			VALUES ($1, $2, $3)
			ON CONFLICT (idempotency_key) DO NOTHING
		`, strings.TrimSpace(dcmd.IdempotencyKey), streamID, initiatedAt.UTC())
		if err != nil {
			return fmt.Errorf("insert transfer idempotency key: %w", err)
		}
		if tag.RowsAffected() == 0 {
			var ownerID string
			if qerr := tx.QueryRow(ctx, `SELECT transfer_id FROM transfers.transfer_idempotency_keys WHERE idempotency_key = $1`, strings.TrimSpace(dcmd.IdempotencyKey)).Scan(&ownerID); qerr != nil {
				return fmt.Errorf("lookup idempotency key owner: %w", qerr)
			}
			if ownerID == streamID {
				// Concurrent duplicate InitiateTransfer for the same transfer_id and idempotency_key: idempotent no-op.
				return nil
			}
			return domain.ErrDuplicateIdempotencyKey
		}

		// Create the subject-scoped erasable DEK exclusively during InitiateTransfer.
		if _, err := h.keyStore.CreateKey(ctx, tx, transferpersist.BankingKeyScope, streamID); err != nil {
			return fmt.Errorf("create transfer banking DEK: %w", err)
		}

		return h.repo.AppendTx(ctx, tx, streamID, version, newEvents)
	})
}

func (h *TransferHandlers) handleEraseTransferBankingDetails(ctx context.Context, cmd cmdv1.EraseTransferBankingDetails) error {
	tid, err := uuid.Parse(strings.TrimSpace(cmd.TransferID))
	if err != nil {
		return domain.ErrInvalidTransferInput
	}
	erasedAt := cmd.ErasedAt
	if erasedAt.IsZero() {
		erasedAt = time.Now().UTC()
	}

	streamID := tid.String()
	err = cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.repo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load transfer stream for erasure: %w", err)
		}
		state := domain.InitialTransfer(streamID)
		for _, ev := range events {
			state = domain.EvolveTransfer(state, ev)
		}
		newEvents, err := domain.DecideEraseTransferBankingDetails(state, domain.EraseTransferBankingDetails{
			TransferID: tid,
			ErasedAt:   erasedAt,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}

		// Append erasure event (inline projection scrubs transfer_summaries),
		// destroy DEK (leaves erasure tombstone), and purge any snapshot atomically.
		if err := h.repo.AppendTx(ctx, tx, streamID, version, newEvents); err != nil {
			return err
		}
		if err := h.keyStore.DestroyKeys(ctx, tx, transferpersist.BankingKeyScope, streamID); err != nil {
			return fmt.Errorf("destroy transfer banking DEK: %w", err)
		}
		if err := h.snapStore.Delete(ctx, tx, transferpersist.StreamTypeTransfer, streamID); err != nil {
			return fmt.Errorf("delete transfer snapshot: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Post-commit cache invalidation (never before tx commits).
	if h.cachingKeyring != nil {
		h.cachingKeyring.Invalidate()
	}
	return nil
}

func adaptMarkSubmitted(state domain.Transfer, c cmdv1.MarkTransferSubmitted) ([]any, error) {
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidTransferInput
	}
	at := c.SubmittedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideMarkTransferSubmitted(state, domain.MarkTransferSubmitted{
		TransferID:        tid,
		ProviderReference: c.ProviderReference,
		SubmittedAt:       at,
	})
}

func adaptCancel(state domain.Transfer, c cmdv1.CancelTransfer) ([]any, error) {
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidTransferInput
	}
	at := c.CancelledAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideCancelTransfer(state, domain.CancelTransfer{
		TransferID:  tid,
		Reason:      c.Reason,
		CancelledAt: at,
	})
}

func adaptRecordSettlement(state domain.Transfer, c cmdv1.RecordProviderSettlement) ([]any, error) {
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidTransferInput
	}
	at := c.SettledAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideRecordProviderSettlement(state, domain.RecordProviderSettlement{
		TransferID:        tid,
		ProviderReference: c.ProviderReference,
		SettlementRail:    c.SettlementRail,
		SettlementBatchID: c.SettlementBatchID,
		SettledAt:         at,
	})
}

func adaptRecordFailure(state domain.Transfer, c cmdv1.RecordProviderFailure) ([]any, error) {
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidTransferInput
	}
	at := c.FailedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideRecordProviderFailure(state, domain.RecordProviderFailure{
		TransferID: tid,
		Reason:     c.Reason,
		FailedAt:   at,
	})
}

func adaptNotifySettlement(state domain.Transfer, c cmdv1.NotifyCustomerOfSettlement) ([]any, error) {
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidTransferInput
	}
	at := c.DispatchedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideNotifyCustomerOfSettlement(state, domain.NotifyCustomerOfSettlement{
		TransferID:   tid,
		DispatchedAt: at,
	})
}
