package reactors

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/consumer"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// PaymentSubmissionReactor implements PaymentSubmissionPolicy on TransferInitiated.
type PaymentSubmissionReactor struct {
	db       cqrspostgres.DBTX
	codec    *persistence.TransferEventCodec
	provider gateways.PaymentProviderClient
}

var _ consumer.Reactor = (*PaymentSubmissionReactor)(nil)

// NewPaymentSubmissionReactor constructs a PaymentSubmissionReactor.
func NewPaymentSubmissionReactor(
	db cqrspostgres.DBTX,
	codec *persistence.TransferEventCodec,
	provider gateways.PaymentProviderClient,
) (*PaymentSubmissionReactor, error) {
	if db == nil || codec == nil || provider == nil {
		return nil, errors.New("transfers reactors: db, codec, and provider are required")
	}
	return &PaymentSubmissionReactor{db: db, codec: codec, provider: provider}, nil
}

// Name returns the unique consumer handler name.
func (r *PaymentSubmissionReactor) Name() string {
	return "transfers_payment_submission_policy"
}

// React decrypts TransferInitiated and submits it to PaymentProvider via the outbound ACL.
// If bank details were already erased before processing, it skips cleanly without DLQ poison.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *PaymentSubmissionReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "TransferInitiated" {
		return nil
	}
	ev, err := r.codec.DecodeOne(ctx, r.db, pe)
	if err != nil {
		return fmt.Errorf("decode TransferInitiated for submission: %w", err)
	}
	initEv, ok := ev.(eventsv1.TransferInitiated)
	if !ok {
		return fmt.Errorf("unexpected event type %T", ev)
	}
	if initEv.DestinationAccountNumber == "" || initEv.DestinationRoutingNumber == "" {
		// Subject was crypto-shredded prior to async submission; ack cleanly.
		return nil
	}
	req := domain.PlanPaymentSubmission(initEv)
	return r.provider.SubmitTransfer(ctx, req)
}
