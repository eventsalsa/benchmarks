package subscribers

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	lendingmessaging "example.com/library-loans/services/backend/internal/component/lending/infra/messaging"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
	"example.com/library-loans/services/backend/internal/component/lending/public/events"
)

// LoanReturnedLateHandler is the inbound ACL from the late-return contract to AssessLateFee.
type LoanReturnedLateHandler struct {
	commandBus *command.Bus
	policy     domain.LateFeePolicy
	clock      func() time.Time
}

// NewLoanReturnedLateHandler creates the inbound ACL handler.
func NewLoanReturnedLateHandler(commandBus *command.Bus, clock func() time.Time) (*LoanReturnedLateHandler, error) {
	if commandBus == nil {
		return nil, fmt.Errorf("command bus is required")
	}
	if clock == nil {
		clock = time.Now
	}
	return &LoanReturnedLateHandler{
		commandBus: commandBus,
		policy:     domain.LateFeePolicy{},
		clock:      clock,
	}, nil
}

// Handle decodes the contract, restores observability, and dispatches AssessLateFee.
func (h *LoanReturnedLateHandler) Handle(msg *message.Message) error {
	if msg == nil {
		return lendingmessaging.Permanent(fmt.Errorf("nil watermill message"))
	}
	envelope, err := cqrsmessaging.ParseFromMap(map[string]string(msg.Metadata))
	if err != nil {
		return lendingmessaging.Permanent(fmt.Errorf("parse contract envelope: %w", err))
	}
	if err := validateEnvelope(envelope); err != nil {
		return lendingmessaging.Permanent(err)
	}
	var wire events.LoanReturnedLate
	if err := proto.Unmarshal(msg.Payload, &wire); err != nil {
		return lendingmessaging.Permanent(fmt.Errorf("decode loan returned late contract: %w", err))
	}
	if err := validateWire(&wire); err != nil {
		return lendingmessaging.Permanent(err)
	}
	eventID := strings.TrimSpace(envelope.EventID)
	if eventID == "" {
		eventID = strings.TrimSpace(msg.UUID)
	}
	if eventID == "" {
		return lendingmessaging.Permanent(fmt.Errorf("missing event id on late return contract"))
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     envelope.TraceID,
		CausationID: eventID,
	})
	domainCmd := h.policy.Assess(domain.LoanReturnedLateNotice{
		CopyID:     wire.GetCopyId(),
		PatronID:   wire.GetPatronId(),
		ReturnRef:  wire.GetReturnRef(),
		DaysLate:   wire.GetDaysLate(),
		FeeCents:   wire.GetFeeCents(),
		AssessedAt: h.clock().UTC(),
	})
	return h.commandBus.Dispatch(ctx, commands.AssessLateFee{
		FeeID:       domainCmd.FeeID,
		CopyID:      domainCmd.CopyID,
		PatronID:    domainCmd.PatronID,
		ReturnRef:   domainCmd.ReturnRef,
		DaysLate:    domainCmd.DaysLate,
		AmountCents: domainCmd.AmountCents,
		AssessedAt:  domainCmd.AssessedAt,
	})
}

func validateEnvelope(envelope cqrsmessaging.Envelope) error {
	if envelope.Kind != cqrsmessaging.KindEvent {
		return fmt.Errorf("unexpected message kind %q", envelope.Kind)
	}
	if envelope.Scope != cqrsmessaging.ScopeContract {
		return fmt.Errorf("unexpected message scope %q", envelope.Scope)
	}
	if envelope.ContentType != cqrsmessaging.ContentTypeProtobuf {
		return fmt.Errorf("unexpected content type %q", envelope.ContentType)
	}
	if envelope.BC != "lending" {
		return fmt.Errorf("unexpected bounded context %q", envelope.BC)
	}
	if envelope.Type != events.LoanReturnedLateV1 {
		return fmt.Errorf("unexpected contract type %q", envelope.Type)
	}
	return nil
}

func validateWire(wire *events.LoanReturnedLate) error {
	if wire == nil {
		return errors.New("empty late return contract")
	}
	if strings.TrimSpace(wire.GetCopyId()) == "" ||
		strings.TrimSpace(wire.GetPatronId()) == "" ||
		strings.TrimSpace(wire.GetReturnRef()) == "" {
		return errors.New("late return contract missing identifiers")
	}
	if wire.GetReturnedAt() == nil || !wire.GetReturnedAt().IsValid() {
		return errors.New("late return contract missing valid returned_at")
	}
	if wire.GetDueAt() == nil || !wire.GetDueAt().IsValid() {
		return errors.New("late return contract missing valid due_at")
	}
	return nil
}
