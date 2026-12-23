package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	domainv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
	"example.com/treasury-ledger/internal/component/transfers/infra/gateways"
	transferpersistence "example.com/treasury-ledger/internal/component/transfers/infra/persistence"
)

// ProviderSubmissionReactor submits newly created transfers to the payment provider.
type ProviderSubmissionReactor struct {
	codec   *transferpersistence.EventCodec
	gateway *gateways.PaymentProviderGateway
	db      postgres.DBTX
}

// NewProviderSubmissionReactor creates the payment-provider submission reactor.
func NewProviderSubmissionReactor(codec *transferpersistence.EventCodec, gateway *gateways.PaymentProviderGateway, db postgres.DBTX) *ProviderSubmissionReactor {
	return &ProviderSubmissionReactor{codec: codec, gateway: gateway, db: db}
}

// Name returns the stable consumer handler name.
func (r *ProviderSubmissionReactor) Name() string {
	return "transfers.provider_submission"
}

// React submits TransferCreated events to the provider outside a database transaction.
func (r *ProviderSubmissionReactor) React(ctx context.Context, event store.PersistedEvent) error {
	if event.EventType != "TransferCreated" {
		return nil
	}
	decoded, err := r.codec.Decode(ctx, r.db, []store.PersistedEvent{event})
	if err != nil {
		return classifyDecodeError(fmt.Errorf("decode TransferCreated event: %w", err))
	}
	if len(decoded) != 1 {
		return failure.Permanent(errUnexpectedEventCount(decoded))
	}
	created, ok := decoded[0].(domainv1.TransferCreated)
	if !ok {
		return failure.Permanent(errUnexpectedEventType(decoded[0]))
	}
	return r.gateway.SubmitTransfer(ctx, gateways.PaymentProviderSubmission{
		TransferID:               created.TransferID,
		CustomerID:               created.CustomerID,
		AmountMinor:              created.AmountMinor,
		Currency:                 created.Currency,
		SourceAccountHolder:      created.SourceAccountHolder,
		SourceAccountNumber:      created.SourceAccountNumber,
		SourceBankCode:           created.SourceBankCode,
		DestinationAccountHolder: created.DestinationAccountHolder,
		DestinationAccountNumber: created.DestinationAccountNumber,
		DestinationBankCode:      created.DestinationBankCode,
		CreatedAt:                created.CreatedAt,
	})
}
