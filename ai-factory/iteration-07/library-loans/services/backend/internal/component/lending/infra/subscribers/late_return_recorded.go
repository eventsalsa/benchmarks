package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	messaging "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// LateReturnRecordedSubscriber is the LateReturnRecorded Inbound ACL: it
// decodes the integration contract, evaluates the pure late-fee policy, and
// dispatches AssessLateFee commands onto the command bus.
type LateReturnRecordedSubscriber struct {
	bus   *command.Bus
	clock func() time.Time
}

// NewLateReturnRecordedSubscriber constructs the LateReturnRecorded inbound ACL handler.
func NewLateReturnRecordedSubscriber(bus *command.Bus, clock func() time.Time) *LateReturnRecordedSubscriber {
	return &LateReturnRecordedSubscriber{bus: bus, clock: clock}
}

// Handle processes one LateReturnRecorded integration message.
func (s *LateReturnRecordedSubscriber) Handle(msg *message.Message) error {
	var contract publiceventsv1.LateReturnRecordedEvent
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return fmt.Errorf("%w: decode late return recorded contract: %v", messaging.ErrPermanentMessage, err)
	}
	notice := domain.LateReturnRecordedNotice{
		CopyID:     contract.GetCopyId(),
		LoanID:     contract.GetLoanId(),
		PatronID:   contract.GetPatronId(),
		LateDays:   contract.GetLateDays(),
		ReturnedAt: contract.GetReturnedAt(),
	}
	assessedAt := s.clock().UTC().Format(time.RFC3339Nano)
	commands := domain.EvaluateLateFeePolicy(notice, assessedAt)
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
