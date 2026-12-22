package subscribers

import (
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"

	publiccommands "treasury-ledger/backend/internal/component/payouts/public/commands"
)

// PrepareBankSubmissionSubscriber decodes routed outbox commands and dispatches PrepareBankSubmission.
type PrepareBankSubmissionSubscriber struct {
	bus *command.Bus
}

// NewPrepareBankSubmissionSubscriber constructs the routed command subscriber.
func NewPrepareBankSubmissionSubscriber(bus *command.Bus) *PrepareBankSubmissionSubscriber {
	return &PrepareBankSubmissionSubscriber{bus: bus}
}

// Handle decodes the public command payload and dispatches it onto the command bus.
func (s *PrepareBankSubmissionSubscriber) Handle(msg *message.Message) error {
	var cmd publiccommands.PrepareBankSubmission
	if err := json.Unmarshal(msg.Payload, &cmd); err != nil {
		return failure.Permanent(fmt.Errorf("decode PrepareBankSubmission command: %w", err))
	}
	return s.bus.Dispatch(eventCausationContext(msg), cmd)
}
