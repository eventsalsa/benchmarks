package subscribers

import (
	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/ThreeDotsLabs/watermill/message"
)

// PatronSuspensionPolicyHandler maps every LateFeeAssessed event to SuspendPatron.
type PatronSuspensionPolicyHandler struct {
	bus *command.Bus
}

func NewPatronSuspensionPolicyHandler(bus *command.Bus) *PatronSuspensionPolicyHandler {
	return &PatronSuspensionPolicyHandler{bus: bus}
}

func (h *PatronSuspensionPolicyHandler) Handle(msg *message.Message) error {
	event, err := decodeEvent[eventsv1.LateFeeAssessed](msg, "LateFeeAssessed")
	if err != nil {
		return err
	}
	cmd := domain.PatronSuspensionPolicy(event)
	return dispatchPolicyCommand(msg, h.bus, cmd)
}
