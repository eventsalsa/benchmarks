package reactors

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// ProviderDispatchPolicy reacts asynchronously to TransferCreated (only when
// within the approval threshold) and TransferApproved by calling
// PaymentProviderGateway and dispatching SubmitTransfer.
type ProviderDispatchPolicy struct {
	pool     *pgxpool.Pool
	rawStore *storepostgres.Store
	codec    *persistence.EventCodec
	gateway  gateways.PaymentProviderGateway
	cmdBus   *command.Bus
}

var _ consumer.Reactor = (*ProviderDispatchPolicy)(nil)

// NewProviderDispatchPolicy constructs a ProviderDispatchPolicy reactor.
func NewProviderDispatchPolicy(
	pool *pgxpool.Pool,
	rawStore *storepostgres.Store,
	codec *persistence.EventCodec,
	gateway gateways.PaymentProviderGateway,
	cmdBus *command.Bus,
) (*ProviderDispatchPolicy, error) {
	if pool == nil || rawStore == nil || codec == nil || gateway == nil || cmdBus == nil {
		return nil, fmt.Errorf("ProviderDispatchPolicy: all dependencies must be non-nil")
	}
	return &ProviderDispatchPolicy{
		pool:     pool,
		rawStore: rawStore,
		codec:    codec,
		gateway:  gateway,
		cmdBus:   cmdBus,
	}, nil
}

// Name returns the consumer handler name.
func (*ProviderDispatchPolicy) Name() string { return "ProviderDispatchPolicy" }

// React decodes TransferCreated or TransferApproved, submits eligible transfers
// to PaymentProviderGateway, and dispatches SubmitTransfer.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor signature
func (p *ProviderDispatchPolicy) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, p.pool, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode event %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}

	var req domain.ProviderDispatchRequest
	switch ev := decoded[0].(type) {
	case eventsv2.TransferCreated:
		if !domain.ShouldDispatchOnCreate(ev) {
			return nil // high-value transfer waits for dual-control approval
		}
		req = domain.PlanProviderDispatch(ev)
	case eventsv1.TransferApproved:
		state, loadErr := p.loadTransferState(ctx, ev.TransferID)
		if loadErr != nil {
			return fmt.Errorf("load transfer %s for approved dispatch: %w", ev.TransferID, loadErr)
		}
		req = domain.PlanProviderDispatchFromTransfer(state)
	default:
		return nil
	}

	dispatchCtx, err := cqrspostgres.ContextWithEventCausation(ctx, pe)
	if err != nil {
		return fmt.Errorf("build event causation context: %w", err)
	}
	providerRef, err := p.gateway.SubmitPayment(dispatchCtx, req)
	if err != nil {
		return fmt.Errorf("submit payment for transfer %s: %w", req.TransferID, err)
	}

	cmd := domain.PlanSubmitAfterDispatch(req.TransferID, providerRef, time.Now().UTC())
	if err := p.cmdBus.Dispatch(dispatchCtx, cmd); err != nil {
		if command.IsRejected(err) {
			// Transfer may have already been cancelled or settled directly; do not poison.
			return nil
		}
		return fmt.Errorf("dispatch SubmitTransfer for %s: %w", req.TransferID, err)
	}
	return nil
}

func (p *ProviderDispatchPolicy) loadTransferState(ctx context.Context, transferID string) (domain.Transfer, error) {
	state := domain.InitialTransfer(transferID)
	err := cqrspostgres.InReadTx(ctx, p.pool, func(txCtx context.Context, tx pgx.Tx) error {
		stream, err := p.rawStore.ReadStream(txCtx, tx, persistence.TransferStreamType, transferID, nil, nil)
		if err != nil {
			return err
		}
		decoded, err := p.codec.Decode(txCtx, tx, stream.Events)
		if err != nil {
			return err
		}
		for _, ev := range decoded {
			state = domain.EvolveTransfer(state, ev)
		}
		return nil
	})
	if err != nil {
		return domain.Transfer{}, err
	}
	if !state.Exists {
		return domain.Transfer{}, domain.ErrTransferNotFound
	}
	return state, nil
}
