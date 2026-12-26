package cqrs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	encpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	commandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

const snapshotEvery int64 = 10

// EventStoreReader combines append and stream read capabilities.
type EventStoreReader interface {
	store.EventStore
	store.StreamReader
}

// ErrorClassifier classifies transfers domain errors as permanent bus rejections.
func ErrorClassifier() func(error) error {
	return func(err error) error {
		switch {
		case errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, public.ErrInvalidAmount):
			return command.Reject(public.ErrInvalidAmount)
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, public.ErrSameAccount):
			return command.Reject(public.ErrSameAccount)
		case errors.Is(err, domain.ErrUnsupportedCurrency), errors.Is(err, public.ErrUnsupportedCurrency):
			return command.Reject(public.ErrUnsupportedCurrency)
		case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, public.ErrCurrencyMismatch):
			return command.Reject(public.ErrCurrencyMismatch)
		case errors.Is(err, domain.ErrInvalidBankingDetails), errors.Is(err, public.ErrInvalidBankingDetails):
			return command.Reject(public.ErrInvalidBankingDetails)
		case errors.Is(err, domain.ErrInvalidTransferID), errors.Is(err, public.ErrInvalidTransferID):
			return command.Reject(public.ErrInvalidTransferID)
		case errors.Is(err, domain.ErrTransferNotFound), errors.Is(err, public.ErrTransferNotFound):
			return command.Reject(public.ErrTransferNotFound)
		case errors.Is(err, domain.ErrTransferAlreadyFailed), errors.Is(err, public.ErrTransferAlreadyFailed):
			return command.Reject(public.ErrTransferAlreadyFailed)
		case errors.Is(err, domain.ErrInvalidCallbackOutcome), errors.Is(err, public.ErrInvalidCallbackOutcome):
			return command.Reject(public.ErrInvalidCallbackOutcome)
		default:
			return nil
		}
	}
}

// Handlers executes transfers commands against PostgreSQL event store + encrypted snapshots.
type Handlers struct {
	pool             *pgxpool.Pool
	es               EventStoreReader
	snapStore        snapshot.Store
	snapTransformers []snapshot.PayloadTransformer
	codec            *persistence.EventCodecAdapter
	keyStore         *encpg.Store
	projection       projections.TransferViewsProjection
	clock            func() time.Time
}

// NewHandlers builds transfers command handlers.
func NewHandlers(
	pool *pgxpool.Pool,
	es EventStoreReader,
	snapStore snapshot.Store,
	snapTransformers []snapshot.PayloadTransformer,
	codec *persistence.EventCodecAdapter,
	keyStore *encpg.Store,
) *Handlers {
	return &Handlers{
		pool:             pool,
		es:               es,
		snapStore:        snapStore,
		snapTransformers: snapTransformers,
		codec:            codec,
		keyStore:         keyStore,
		clock:            func() time.Time { return time.Now().UTC() },
	}
}

// HandleInitiateTransfer creates the per-transfer rotatable DEK, appends TransferInitiated,
// updates transfers.transfer_views inline, and commits atomically in one transaction.
func (h *Handlers) HandleInitiateTransfer(ctx context.Context, cmd *commandsv1.InitiateTransfer) error {
	tid, err := uuid.Parse(cmd.GetTransferId())
	if err != nil {
		return domain.ErrInvalidTransferID
	}
	srcID, err := uuid.Parse(cmd.GetSourceAccountId())
	if err != nil {
		return domain.ErrSameAccount
	}
	dstID, err := uuid.Parse(cmd.GetDestinationAccountId())
	if err != nil {
		return domain.ErrSameAccount
	}

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := tid.String()
		state, version, err := h.loadTransferTx(ctx, tx, streamID)
		if err != nil {
			return err
		}

		events, err := domain.DecideInitiate(state, domain.InitiateTransfer{
			TransferID:           tid,
			SourceAccountID:      srcID,
			DestinationAccountID: dstID,
			AmountCents:          cmd.GetAmountCents(),
			Currency:             cmd.GetCurrency(),
			AccountNumber:        cmd.GetAccountNumber(),
			RoutingNumber:        cmd.GetRoutingNumber(),
			IdempotencyKey:       cmd.GetIdempotencyKey(),
			InitiatedAt:          h.clock(),
		})
		if err != nil || len(events) == 0 {
			return err
		}

		if version == 0 {
			if _, err := h.keyStore.CreateKey(ctx, tx, persistence.DEKScopeTransfer, streamID); err != nil {
				return fmt.Errorf("create transfer dek: %w", err)
			}
		}

		return h.appendAndProjectTx(ctx, tx, streamID, version, state, events)
	})
}

// HandleRecordSettlementCallback appends TransferSettled or TransferFailed atomically with inline views.
func (h *Handlers) HandleRecordSettlementCallback(ctx context.Context, cmd *commandsv1.RecordSettlementCallback) error {
	tid, err := uuid.Parse(cmd.GetTransferId())
	if err != nil {
		return domain.ErrInvalidTransferID
	}

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := tid.String()
		state, version, err := h.loadTransferTx(ctx, tx, streamID)
		if err != nil {
			return err
		}

		events, err := domain.DecideRecordSettlement(state, domain.RecordSettlementCallback{
			TransferID:        tid,
			ProviderReference: cmd.GetProviderReference(),
			Outcome:           cmd.GetOutcome(),
			Reason:            cmd.GetReason(),
			OccurredAt:        h.clock(),
		})
		if err != nil || len(events) == 0 {
			return err
		}

		return h.appendAndProjectTx(ctx, tx, streamID, version, state, events)
	})
}

func (h *Handlers) loadTransferTx(ctx context.Context, tx pgx.Tx, streamID string) (domain.Transfer, int64, error) {
	state := domain.InitialTransfer(streamID)
	var fromVersion *int64
	var version int64

	if h.snapStore != nil {
		snap, err := h.snapStore.Get(ctx, tx, persistence.StreamTypeTransfer, streamID, 1)
		if err == nil && snap.StreamVersion > 0 && len(snap.Payload) > 0 {
			payload := snap.Payload
			meta := snapshot.PayloadMeta{
				StreamType:    persistence.StreamTypeTransfer,
				StreamID:      streamID,
				StreamVersion: snap.StreamVersion,
				SchemaVersion: snap.SchemaVersion,
			}
			for i := len(h.snapTransformers) - 1; i >= 0; i-- {
				payload, err = h.snapTransformers[i].Restore(ctx, tx, meta, payload)
				if err != nil {
					return state, 0, fmt.Errorf("restore transfer snapshot: %w", err)
				}
			}
			if err := json.Unmarshal(payload, &state); err == nil {
				version = snap.StreamVersion
				next := version + 1
				fromVersion = &next
			}
		}
	}

	stream, err := h.es.ReadStream(ctx, tx, persistence.StreamTypeTransfer, streamID, fromVersion, nil)
	if err != nil {
		return state, 0, fmt.Errorf("load transfer stream %s: %w", streamID, err)
	}
	if len(stream.Events) == 0 {
		return state, version, nil
	}
	decoded, err := h.codec.Decode(ctx, tx, stream.Events)
	if err != nil {
		return state, 0, fmt.Errorf("decode transfer stream %s: %w", streamID, err)
	}
	for i, ev := range decoded {
		state = domain.EvolveTransfer(state, ev)
		version = stream.Events[i].StreamVersion
	}
	return state, version, nil
}

func (h *Handlers) appendAndProjectTx(
	ctx context.Context,
	tx pgx.Tx,
	streamID string,
	currentVersion int64,
	state domain.Transfer,
	events []any,
) error {
	encoded, err := h.codec.Encode(ctx, tx, persistence.StreamTypeTransfer, streamID, events)
	if err != nil {
		return fmt.Errorf("encode transfer events: %w", err)
	}
	expected := store.Exact(currentVersion)
	if currentVersion == 0 {
		expected = store.NoStream()
	}
	res, err := h.es.Append(ctx, tx, expected, encoded)
	if err != nil {
		return err
	}
	for i, ev := range events {
		if err := h.projection.Apply(ctx, tx, res.Events[i], ev); err != nil {
			return fmt.Errorf("project transfer view: %w", err)
		}
		state = domain.EvolveTransfer(state, ev)
	}
	if h.snapStore != nil && len(res.Events) > 0 {
		newVersion := res.Events[len(res.Events)-1].StreamVersion
		if newVersion%snapshotEvery == 0 {
			payload, err := json.Marshal(state)
			if err != nil {
				return fmt.Errorf("marshal transfer snapshot: %w", err)
			}
			meta := snapshot.PayloadMeta{
				StreamType:    persistence.StreamTypeTransfer,
				StreamID:      streamID,
				StreamVersion: newVersion,
				SchemaVersion: 1,
			}
			for _, tr := range h.snapTransformers {
				payload, err = tr.Transform(ctx, tx, meta, payload)
				if err != nil {
					return fmt.Errorf("transform transfer snapshot: %w", err)
				}
			}
			if err := h.snapStore.Put(ctx, tx, &snapshot.Snapshot{
				StreamType:    persistence.StreamTypeTransfer,
				StreamID:      streamID,
				StreamVersion: newVersion,
				SchemaVersion: 1,
				Payload:       payload,
			}); err != nil {
				return fmt.Errorf("save transfer snapshot: %w", err)
			}
		}
	}
	return nil
}
