package subscribers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	compliancecommands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	contractsv2 "example.com/treasury-ledger/internal/component/transfers/public/events/v2"
)

// ContextHook optionally enriches the message context before command dispatch (used for test tracing).
type ContextHook func(ctx context.Context, msg *message.Message) context.Context

// SettlementV2Handler translates the v2 settlement contract into a compliance review command.
type SettlementV2Handler struct {
	bus        *command.Bus
	thresholds map[string]int64
	clock      func() time.Time
	hook       ContextHook
}

// NewSettlementV2Handler creates the compliance inbound ACL subscriber handler.
func NewSettlementV2Handler(bus *command.Bus, thresholds map[string]int64, clock func() time.Time) *SettlementV2Handler {
	if clock == nil {
		clock = time.Now
	}
	copied := make(map[string]int64, len(thresholds))
	for currency, threshold := range thresholds {
		copied[currency] = threshold
	}
	return &SettlementV2Handler{bus: bus, thresholds: copied, clock: clock}
}

// WithContextHook installs an optional context decorator.
func (h *SettlementV2Handler) WithContextHook(hook ContextHook) *SettlementV2Handler {
	h.hook = hook
	return h
}

// HandleMessage implements the Watermill consumer handler.
func (h *SettlementV2Handler) HandleMessage(msg *message.Message) error {
	envelope, err := cqrsmessaging.ParseFromMap(map[string]string(msg.Metadata))
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid compliance settlement contract metadata: %w", err))
	}
	if envelope.Kind != cqrsmessaging.KindEvent ||
		envelope.Scope != cqrsmessaging.ScopeContract ||
		envelope.BC != "transfers" ||
		envelope.Type != transferspublic.TopicTransferSettledV2 ||
		envelope.ContentType != cqrsmessaging.ContentTypeProtobuf ||
		envelope.Encryption != cqrsmessaging.EncryptionNone {
		return failure.Permanent(fmt.Errorf("unexpected compliance settlement contract envelope"))
	}
	var contract contractsv2.TransferSettled
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("decode compliance settlement contract: %w", err))
	}
	transferID := contract.GetTransferId()
	if !canonicalUUID(transferID) {
		return failure.Permanent(fmt.Errorf("settlement v2 contract transfer_id must be a canonical UUID"))
	}
	customerID := contract.GetCustomerId()
	if !canonicalUUID(customerID) {
		return failure.Permanent(fmt.Errorf("settlement v2 contract customer_id must be a canonical UUID"))
	}
	if contract.GetAmountMinor() <= 0 {
		return failure.Permanent(fmt.Errorf("settlement v2 contract amount_minor must be positive"))
	}
	currency := contract.GetCurrency()
	if !validCurrency(currency) {
		return failure.Permanent(fmt.Errorf("settlement v2 contract currency must be three uppercase letters"))
	}
	debitAccount := strings.TrimSpace(contract.GetDebitAccount())
	creditAccount := strings.TrimSpace(contract.GetCreditAccount())
	if debitAccount == "" || creditAccount == "" || debitAccount == creditAccount {
		return failure.Permanent(fmt.Errorf("settlement v2 contract debit_account and credit_account must be non-empty and distinct"))
	}
	if strings.TrimSpace(contract.GetProviderReference()) == "" {
		return failure.Permanent(fmt.Errorf("settlement v2 contract provider_reference is required"))
	}
	if strings.TrimSpace(contract.GetProviderEventId()) == "" {
		return failure.Permanent(fmt.Errorf("settlement v2 contract provider_event_id is required"))
	}
	settledAt := contract.GetSettledAt()
	if settledAt == nil || !settledAt.IsValid() {
		return failure.Permanent(fmt.Errorf("settlement v2 contract settled_at is invalid"))
	}
	threshold, configured := domain.HighValueThreshold(h.thresholds, currency)
	if !configured || contract.GetAmountMinor() < threshold {
		return nil
	}
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     envelope.TraceID,
		CausationID: envelope.EventID,
	})
	if h.hook != nil {
		ctx = h.hook(ctx, msg)
	}
	return h.bus.Dispatch(ctx, compliancecommands.RequestComplianceReview{
		TransferID:     transferID,
		CustomerID:     customerID,
		AmountMinor:    contract.GetAmountMinor(),
		Currency:       currency,
		ThresholdMinor: threshold,
		SettledAt:      timestamppbTime(settledAt),
		RequestedAt:    h.clock().UTC(),
	})
}

func canonicalUUID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed != uuid.Nil && parsed.String() == value
}

func validCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for i := 0; i < len(currency); i++ {
		if currency[i] < 'A' || currency[i] > 'Z' {
			return false
		}
	}
	return true
}

func timestamppbTime(ts *timestamppb.Timestamp) time.Time {
	return ts.AsTime().UTC()
}
