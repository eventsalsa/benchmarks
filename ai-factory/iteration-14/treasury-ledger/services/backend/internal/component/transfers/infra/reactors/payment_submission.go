package reactors

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/consumer"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// PaymentSubmissionReactor implements PaymentSubmissionPolicy on TransferInitiated (when at or below
// the approval threshold) and on TransferApproved (after dual-control approval).
type PaymentSubmissionReactor struct {
	db       cqrspostgres.TxBeginner
	reader   store.StreamReader
	codec    *persistence.TransferEventCodec
	provider gateways.PaymentProviderClient
}

var _ consumer.Reactor = (*PaymentSubmissionReactor)(nil)

// NewPaymentSubmissionReactor constructs a PaymentSubmissionReactor.
func NewPaymentSubmissionReactor(
	db cqrspostgres.TxBeginner,
	reader store.StreamReader,
	codec *persistence.TransferEventCodec,
	provider gateways.PaymentProviderClient,
) (*PaymentSubmissionReactor, error) {
	if db == nil || reader == nil || codec == nil || provider == nil {
		return nil, errors.New("transfers reactors: db, reader, codec, and provider are required")
	}
	return &PaymentSubmissionReactor{
		db:       db,
		reader:   reader,
		codec:    codec,
		provider: provider,
	}, nil
}

// Name returns the unique consumer handler name.
func (r *PaymentSubmissionReactor) Name() string {
	return "transfers_payment_submission_policy"
}

// React handles TransferInitiated (v1/v2) and TransferApproved events and submits eligible
// transfers to PaymentProvider via the outbound ACL.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *PaymentSubmissionReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "TransferInitiated":
		var initEv eventsv2.TransferInitiated
		if err := cqrspostgres.InReadTx(ctx, r.db, func(txCtx context.Context, tx pgx.Tx) error {
			ev, dErr := r.codec.DecodeOne(txCtx, tx, pe)
			if dErr != nil {
				return dErr
			}
			typed, ok := ev.(eventsv2.TransferInitiated)
			if !ok {
				return fmt.Errorf("unexpected event type %T", ev)
			}
			initEv = typed
			return nil
		}); err != nil {
			return fmt.Errorf("decode TransferInitiated for submission: %w", err)
		}
		req := domain.PlanPaymentSubmission(initEv)
		if req == nil {
			// High-value transfer requires dual-control approval before dispatch.
			return nil
		}
		if req.DestinationAccountNumber == "" || req.DestinationRoutingNumber == "" {
			// Subject was crypto-shredded prior to async submission; ack cleanly.
			return nil
		}
		return r.provider.SubmitTransfer(ctx, *req)

	case "TransferApproved":
		var state domain.Transfer
		if err := cqrspostgres.InReadTx(ctx, r.db, func(txCtx context.Context, tx pgx.Tx) error {
			ev, dErr := r.codec.DecodeOne(txCtx, tx, pe)
			if dErr != nil {
				return dErr
			}
			approved, ok := ev.(eventsv1.TransferApproved)
			if !ok {
				return fmt.Errorf("unexpected event type %T", ev)
			}
			stream, sErr := r.reader.ReadStream(txCtx, tx, persistence.StreamTypeTransfer, approved.TransferID, nil, nil)
			if sErr != nil {
				return sErr
			}
			decoded, decErr := r.codec.Decode(txCtx, tx, stream.Events)
			if decErr != nil {
				return decErr
			}
			st := domain.InitialTransfer(approved.TransferID)
			for _, dev := range decoded {
				st = domain.EvolveTransfer(st, dev)
			}
			state = st
			return nil
		}); err != nil {
			return fmt.Errorf("load Transfer for approved submission: %w", err)
		}
		if state.BankDetailsErased || state.DestinationAccountNumber == "" || state.DestinationRoutingNumber == "" {
			// Subject was crypto-shredded prior to dispatch; ack cleanly.
			return nil
		}
		return r.provider.SubmitTransfer(ctx, domain.PlanPaymentSubmissionFromTransfer(state))

	default:
		return nil
	}
}
