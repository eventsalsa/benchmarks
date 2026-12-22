package subscribers

import (
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"

	publiccommands "treasury-ledger/backend/internal/component/payouts/public/commands"
)

// RecordPayoutAuditSubscriber decodes routed outbox commands and dispatches RecordPayoutAudit.
type RecordPayoutAuditSubscriber struct {
	bus *command.Bus
}

// NewRecordPayoutAuditSubscriber constructs the routed command subscriber.
func NewRecordPayoutAuditSubscriber(bus *command.Bus) *RecordPayoutAuditSubscriber {
	return &RecordPayoutAuditSubscriber{bus: bus}
}

// Handle decodes the public command payload and dispatches it onto the command bus.
func (s *RecordPayoutAuditSubscriber) Handle(msg *message.Message) error {
	var cmd publiccommands.RecordPayoutAudit
	if err := json.Unmarshal(msg.Payload, &cmd); err != nil {
		return failure.Permanent(fmt.Errorf("decode RecordPayoutAudit command: %w", err))
	}
	return s.bus.Dispatch(eventCausationContext(msg), cmd)
}
