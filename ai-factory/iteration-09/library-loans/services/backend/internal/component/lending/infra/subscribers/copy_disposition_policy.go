package subscribers

import (
	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/ThreeDotsLabs/watermill/message"
)

// CopyDispositionPolicyHandler maps LoanReturned to RestockCopy or QuarantineCopy.
type CopyDispositionPolicyHandler struct {
	bus *command.Bus
}

func NewCopyDispositionPolicyHandler(bus *command.Bus) *CopyDispositionPolicyHandler {
	return &CopyDispositionPolicyHandler{bus: bus}
}

func (h *CopyDispositionPolicyHandler) Handle(msg *message.Message) error {
	event, err := decodeEvent[eventsv1.LoanReturned](msg, "LoanReturned")
	if err != nil {
		return err
	}
	selection := domain.CopyDispositionPolicy(event)
	if selection.Quarantine != nil {
		return dispatchPolicyCommand(msg, h.bus, *selection.Quarantine)
	}
	if selection.Restock != nil {
		return dispatchPolicyCommand(msg, h.bus, *selection.Restock)
	}
	return nil
}
