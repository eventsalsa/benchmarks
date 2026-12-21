package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	messaging "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// ReservationPolicySubscriber is the LoanReturned Inbound ACL: it decodes the
// returned-copy integration contract, evaluates the pure reservation policy,
// and dispatches OfferNextReservation commands onto the command bus.
type ReservationPolicySubscriber struct {
	bus *command.Bus
}

// NewReservationPolicySubscriber constructs the LoanReturned inbound ACL handler.
func NewReservationPolicySubscriber(bus *command.Bus) *ReservationPolicySubscriber {
	return &ReservationPolicySubscriber{bus: bus}
}

// Handle processes one LoanReturned integration message.
func (s *ReservationPolicySubscriber) Handle(msg *message.Message) error {
	var contract publiceventsv1.LoanReturnedEvent
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return fmt.Errorf("%w: decode loan returned contract: %v", messaging.ErrPermanentMessage, err)
	}
	notice := domain.LoanReturnedNotice{
		CopyID:     contract.GetCopyId(),
		LoanID:     contract.GetLoanId(),
		PatronID:   contract.GetPatronId(),
		ReturnedAt: contract.GetReturnedAt(),
		DueAt:      contract.GetDueAt(),
		LateDays:   contract.GetLateDays(),
	}
	commands := domain.EvaluateReservationPolicy(notice)
	if len(commands) == 0 {
		return nil
	}
	eventID := msg.Metadata.Get("event_id")
	if eventID == "" {
		eventID = contract.GetEventId()
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     msg.Metadata.Get("trace_id"),
		CausationID: eventID,
		CommandID:   "",
	})
	for _, cmd := range commands {
		if err := s.bus.Dispatch(ctx, cmd); err != nil {
			return err
		}
	}
	return nil
}
