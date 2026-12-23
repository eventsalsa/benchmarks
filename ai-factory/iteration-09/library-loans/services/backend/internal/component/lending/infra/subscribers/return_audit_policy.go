package subscribers

import (
	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/ThreeDotsLabs/watermill/message"
)

// ReturnAuditPolicyHandler maps every LoanReturned event to RecordReturnAudit.
type ReturnAuditPolicyHandler struct {
	bus *command.Bus
}

func NewReturnAuditPolicyHandler(bus *command.Bus) *ReturnAuditPolicyHandler {
	return &ReturnAuditPolicyHandler{bus: bus}
}

func (h *ReturnAuditPolicyHandler) Handle(msg *message.Message) error {
	event, err := decodeEvent[eventsv1.LoanReturned](msg, "LoanReturned")
	if err != nil {
		return err
	}
	cmd := domain.ReturnAuditPolicy(event)
	return dispatchPolicyCommand(msg, h.bus, cmd)
}
