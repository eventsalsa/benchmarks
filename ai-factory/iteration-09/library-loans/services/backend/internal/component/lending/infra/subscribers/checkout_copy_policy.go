package subscribers

import (
	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/ThreeDotsLabs/watermill/message"
)

// CheckoutCopyPolicyHandler maps LoanCheckedOut to MarkCopyOnLoan.
type CheckoutCopyPolicyHandler struct {
	bus *command.Bus
}

func NewCheckoutCopyPolicyHandler(bus *command.Bus) *CheckoutCopyPolicyHandler {
	return &CheckoutCopyPolicyHandler{bus: bus}
}

func (h *CheckoutCopyPolicyHandler) Handle(msg *message.Message) error {
	event, err := decodeEvent[eventsv1.LoanCheckedOut](msg, "LoanCheckedOut")
	if err != nil {
		return err
	}
	cmd := domain.CheckoutCopyPolicy(event)
	return dispatchPolicyCommand(msg, h.bus, cmd)
}
