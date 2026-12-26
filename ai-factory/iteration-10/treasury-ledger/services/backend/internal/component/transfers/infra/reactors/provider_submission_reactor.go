package reactors

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

// ProviderSubmissionReactor reacts to TransferInitiated by submitting the payout instruction
// to PaymentProvider via the Outbound ACL and dispatching MarkTransferSubmitted.
type ProviderSubmissionReactor struct {
	redactedCodec *persistence.Codec[struct{}]
	provider      *gateways.PaymentProviderClient
	cmdBus        *command.Bus
}

func NewProviderSubmissionReactor(
	redactedCodec *persistence.Codec[struct{}],
	provider *gateways.PaymentProviderClient,
	cmdBus *command.Bus,
) *ProviderSubmissionReactor {
	return &ProviderSubmissionReactor{
		redactedCodec: redactedCodec,
		provider:      provider,
		cmdBus:        cmdBus,
	}
}

func (r *ProviderSubmissionReactor) Name() string {
	return "transfers.provider_submission_policy"
}

func (r *ProviderSubmissionReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.redactedCodec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("provider_submission decode %s: %w", pe.EventType, err)
	}
	ev, ok := decoded.(eventsv1.TransferInitiated)
	if !ok {
		return nil
	}

	ref, err := r.provider.SubmitPayout(ctx, gateways.SubmitPayoutRequest{
		TransferID:           ev.TransferID.String(),
		IdempotencyKey:       ev.TransferID.String(),
		AmountMinor:          ev.AmountMinor,
		Currency:             ev.Currency,
		SourceAccountID:      ev.SourceAccountID,
		DestinationAccountID: ev.DestinationAccountID,
	})
	if err != nil {
		return fmt.Errorf("submit payout to provider: %w", err)
	}

	causeCtx, err := cqrspostgres.ContextWithEventCausation(ctx, pe)
	if err != nil {
		return err
	}
	if err := r.cmdBus.Dispatch(causeCtx, cmdv1.MarkTransferSubmitted{
		TransferID:        ev.TransferID.String(),
		ProviderReference: ref,
		SubmittedAt:       time.Now().UTC(),
	}); err != nil && !command.IsRejected(err) {
		return fmt.Errorf("dispatch MarkTransferSubmitted: %w", err)
	}
	return nil
}
