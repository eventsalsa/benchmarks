package cqrs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	commandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
)

const (
	streamTypeAccount            = "Account"
	streamTypeJournalEntry       = "JournalEntry"
	snapshotEvery          int64 = 10
)

// EventStoreReader combines append and stream read capabilities.
type EventStoreReader interface {
	store.EventStore
	store.StreamReader
}

// ErrorClassifier classifies ledger domain errors as permanent bus rejections.
func ErrorClassifier() func(error) error {
	return func(err error) error {
		switch {
		case errors.Is(err, domain.ErrDuplicateAccountCode), errors.Is(err, public.ErrDuplicateAccountCode):
			return command.Reject(public.ErrDuplicateAccountCode)
		case errors.Is(err, domain.ErrUnsupportedCurrency), errors.Is(err, public.ErrUnsupportedCurrency):
			return command.Reject(public.ErrUnsupportedCurrency)
		case errors.Is(err, domain.ErrInvalidAccountType), errors.Is(err, public.ErrInvalidAccountType):
			return command.Reject(public.ErrInvalidAccountType)
		case errors.Is(err, domain.ErrInvalidAccount), errors.Is(err, public.ErrInvalidAccount):
			return command.Reject(public.ErrInvalidAccount)
		case errors.Is(err, domain.ErrUnbalancedEntry), errors.Is(err, public.ErrUnbalancedEntry):
			return command.Reject(public.ErrUnbalancedEntry)
		case errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, public.ErrInvalidAmount):
			return command.Reject(public.ErrInvalidAmount)
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, public.ErrSameAccount):
			return command.Reject(public.ErrSameAccount)
		default:
			return nil
		}
	}
}

// Handlers executes ledger commands against PostgreSQL event store + snapshots.
type Handlers struct {
	pool       *pgxpool.Pool
	es         EventStoreReader
	snapStore  snapshot.Store
	projection projections.LedgerProjection
	clock      func() time.Time
}

// NewHandlers constructs ledger command handlers.
func NewHandlers(pool *pgxpool.Pool, es EventStoreReader, snapStore snapshot.Store) *Handlers {
	return &Handlers{
		pool:      pool,
		es:        es,
		snapStore: snapStore,
		clock:     func() time.Time { return time.Now().UTC() },
	}
}

// HandleOpenAccount opens a new ledger account atomically with its inline balance row.
func (h *Handlers) HandleOpenAccount(ctx context.Context, cmd *commandsv1.OpenAccount) error {
	aid, err := uuid.Parse(cmd.GetAccountId())
	if err != nil {
		return domain.ErrInvalidAccount
	}

	err = cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := aid.String()
		state := domain.InitialAccount(streamID)
		var version int64

		stream, err := h.es.ReadStream(ctx, tx, streamTypeAccount, streamID, nil, nil)
		if err != nil {
			return fmt.Errorf("load account stream: %w", err)
		}
		for _, pe := range stream.Events {
			ev, err := persistence.FromESEvent(pe)
			if err != nil {
				return err
			}
			state = domain.EvolveAccount(state, ev)
			version = pe.StreamVersion
		}

		events, err := domain.DecideOpenAccount(state, domain.OpenAccount{
			AccountID:   aid,
			Code:        cmd.GetCode(),
			Name:        cmd.GetName(),
			AccountType: cmd.GetAccountType(),
			Currency:    cmd.GetCurrency(),
			OpenedAt:    h.clock(),
		})
		if err != nil || len(events) == 0 {
			return err
		}

		encoded, err := persistence.ToESEvents(streamTypeAccount, streamID, events)
		if err != nil {
			return err
		}
		expected := store.Exact(version)
		if version == 0 {
			expected = store.NoStream()
		}
		res, err := h.es.Append(ctx, tx, expected, encoded)
		if err != nil {
			return err
		}
		for i, ev := range events {
			if err := h.projection.Apply(ctx, tx, res.Events[i], ev); err != nil {
				return err
			}
			state = domain.EvolveAccount(state, ev)
		}
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrDuplicateAccountCode
	}
	return err
}

// HandlePostSettlementEntry atomically posts a balanced double-entry journal posting.
// Idempotent per transfer_id (stream ID == transfer_id).
func (h *Handlers) HandlePostSettlementEntry(ctx context.Context, cmd *commandsv1.PostSettlementEntry) error {
	tid, err := uuid.Parse(cmd.GetTransferId())
	if err != nil {
		return domain.ErrUnbalancedEntry
	}
	eid, err := uuid.Parse(cmd.GetEntryId())
	if err != nil {
		return domain.ErrUnbalancedEntry
	}
	debitID, err := uuid.Parse(cmd.GetDebitAccountId())
	if err != nil {
		return domain.ErrSameAccount
	}
	creditID, err := uuid.Parse(cmd.GetCreditAccountId())
	if err != nil {
		return domain.ErrSameAccount
	}

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := tid.String()
		state := domain.InitialJournalEntry(streamID)
		var version int64

		stream, err := h.es.ReadStream(ctx, tx, streamTypeJournalEntry, streamID, nil, nil)
		if err != nil {
			return fmt.Errorf("load journal entry stream: %w", err)
		}
		for _, pe := range stream.Events {
			ev, err := persistence.FromESEvent(pe)
			if err != nil {
				return err
			}
			state = domain.EvolveJournalEntry(state, ev)
			version = pe.StreamVersion
		}

		events, err := domain.DecidePostSettlementEntry(state, domain.PostSettlementEntry{
			EntryID:           eid,
			TransferID:        tid,
			DebitAccountID:    debitID,
			CreditAccountID:   creditID,
			AmountCents:       cmd.GetAmountCents(),
			Currency:          cmd.GetCurrency(),
			ProviderReference: cmd.GetProviderReference(),
			PostedAt:          h.clock(),
		})
		if err != nil || len(events) == 0 {
			return err
		}

		encoded, err := persistence.ToESEvents(streamTypeJournalEntry, streamID, events)
		if err != nil {
			return err
		}
		expected := store.Exact(version)
		if version == 0 {
			expected = store.NoStream()
		}
		res, err := h.es.Append(ctx, tx, expected, encoded)
		if err != nil {
			return err
		}
		for i, ev := range events {
			if err := h.projection.Apply(ctx, tx, res.Events[i], ev); err != nil {
				return err
			}
			state = domain.EvolveJournalEntry(state, ev)
		}
		if h.snapStore != nil && len(res.Events) > 0 {
			newVersion := res.Events[len(res.Events)-1].StreamVersion
			if newVersion%snapshotEvery == 0 {
				payload, err := json.Marshal(state)
				if err != nil {
					return err
				}
				if err := h.snapStore.Put(ctx, tx, &snapshot.Snapshot{
					StreamType:    streamTypeJournalEntry,
					StreamID:      streamID,
					StreamVersion: newVersion,
					SchemaVersion: 1,
					Payload:       payload,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
