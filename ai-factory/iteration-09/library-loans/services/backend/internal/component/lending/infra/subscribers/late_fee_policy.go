package subscribers

import (
	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/ThreeDotsLabs/watermill/message"
)

// LateFeePolicyHandler maps overdue LoanReturned events to AssessLateFee.
type LateFeePolicyHandler struct {
	bus *command.Bus
}

func NewLateFeePolicyHandler(bus *command.Bus) *LateFeePolicyHandler {
	return &LateFeePolicyHandler{bus: bus}
}

func (h *LateFeePolicyHandler) Handle(msg *message.Message) error {
	event, err := decodeEvent[eventsv1.LoanReturned](msg, "LoanReturned")
	if err != nil {
		return err
	}
	cmd, ok := domain.LateFeePolicy(event)
	if !ok {
		return nil
	}
	return dispatchPolicyCommand(msg, h.bus, cmd)
}
