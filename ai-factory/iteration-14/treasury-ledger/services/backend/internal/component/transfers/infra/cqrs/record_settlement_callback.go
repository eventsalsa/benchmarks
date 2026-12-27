package cqrs

import (
	"context"
	"strings"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// RecordSettlementCallbackHandler applies a verified payment-provider settlement callback.
type RecordSettlementCallbackHandler struct {
	inner command.Handler[domain.RecordSettlementCallback]
}

// NewRecordSettlementCallbackHandler constructs a RecordSettlementCallbackHandler.
func NewRecordSettlementCallbackHandler(rt *TransferRuntime) (*RecordSettlementCallbackHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.RecordSettlementCallback) string { return cmd.TransferID },
		domain.DecideRecordSettlementCallback,
	)
	if err != nil {
		return nil, err
	}
	return &RecordSettlementCallbackHandler{inner: inner}, nil
}

// Handle executes RecordSettlementCallback through the snapshot-backed adapter.
func (h *RecordSettlementCallbackHandler) Handle(ctx context.Context, pb *cmdsv1.RecordSettlementCallback) error {
	if pb == nil {
		return domain.ErrInvalidTransferRequest
	}
	var outcome string
	switch pb.GetOutcome() {
	case cmdsv1.SettlementOutcome_SETTLEMENT_OUTCOME_SETTLED:
		outcome = domain.SettlementOutcomeSettled
	case cmdsv1.SettlementOutcome_SETTLEMENT_OUTCOME_FAILED:
		outcome = domain.SettlementOutcomeFailed
	default:
		return domain.ErrInvalidTransferRequest
	}
	occurredAt, ok := timestamps.ToTime(pb.GetOccurredAt())
	if !ok {
		occurredAt = time.Now().UTC()
	}

	cmd := domain.RecordSettlementCallback{
		TransferID:  strings.TrimSpace(pb.GetTransferId()),
		Outcome:     outcome,
		AmountMinor: pb.GetAmountMinor(),
		Currency:    strings.TrimSpace(pb.GetCurrency()),
		ProviderRef: strings.TrimSpace(pb.GetProviderRef()),
		ReasonCode:  strings.TrimSpace(pb.GetReasonCode()),
		OccurredAt:  occurredAt,
	}
	return h.inner.Handle(ctx, cmd)
}
