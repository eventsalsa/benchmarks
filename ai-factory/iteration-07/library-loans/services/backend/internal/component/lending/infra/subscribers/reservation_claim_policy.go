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

// ReservationClaimPolicySubscriber is the ReservationClaimRequested Inbound
// ACL: it decodes the claim-requested integration contract, evaluates the pure
// reservation-claim policy, and dispatches ClaimReservation commands onto the
// command bus.
type ReservationClaimPolicySubscriber struct {
	bus *command.Bus
}

// NewReservationClaimPolicySubscriber constructs the ReservationClaimRequested inbound ACL handler.
func NewReservationClaimPolicySubscriber(bus *command.Bus) *ReservationClaimPolicySubscriber {
	return &ReservationClaimPolicySubscriber{bus: bus}
}

// Handle processes one ReservationClaimRequested integration message.
func (s *ReservationClaimPolicySubscriber) Handle(msg *message.Message) error {
	var contract publiceventsv1.ReservationClaimRequestedEvent
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return fmt.Errorf("%w: decode reservation claim requested contract: %v", messaging.ErrPermanentMessage, err)
	}
	notice := domain.ReservationClaimRequestedNotice{
		CopyID:        contract.GetCopyId(),
		ReservationID: contract.GetReservationId(),
		LoanID:        contract.GetLoanId(),
		PatronID:      contract.GetPatronId(),
		ClaimedAt:     contract.GetClaimedAt(),
	}
	commands := domain.EvaluateReservationClaimPolicy(notice)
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
