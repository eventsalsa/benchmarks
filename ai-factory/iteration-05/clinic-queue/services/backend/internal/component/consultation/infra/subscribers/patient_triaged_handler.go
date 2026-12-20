package subscribers

import (
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain"
	triageevents "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/events"
)

type PatientTriagedHandler struct {
	commandBus *command.Bus
}

func NewPatientTriagedHandler(bus *command.Bus) *PatientTriagedHandler {
	return &PatientTriagedHandler{commandBus: bus}
}

func (h *PatientTriagedHandler) HandleMessage(msg *message.Message) error {
	payload := &triageevents.PatientTriagedV1{}
	if err := proto.Unmarshal(msg.Payload, payload); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientTriagedV1: %w", err))
	}
	if payload.AssessedAt == nil || !payload.AssessedAt.IsValid() {
		return failure.Permanent(errors.New("PatientTriagedV1: assessed_at guard failed"))
	}

	startCmd, err := domain.HandlePatientTriagedNotice(domain.PatientTriagedNotice{
		TicketID:   payload.TicketId,
		PatientID:  payload.PatientId,
		Priority:   payload.Priority,
		AssessedAt: payload.AssessedAt.AsTime(),
	})
	if err != nil {
		return failure.Permanent(fmt.Errorf("PatientTriagedV1 notice: %w", err))
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		CommandID:   "",
		TraceID:     msg.Metadata.Get("trace_id"),
		CausationID: msg.Metadata.Get("event_id"),
	})
	return h.commandBus.Dispatch(ctx, startCmd)
}
