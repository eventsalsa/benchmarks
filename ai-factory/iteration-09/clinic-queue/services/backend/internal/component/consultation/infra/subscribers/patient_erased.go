package subscribers

import (
	"fmt"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

type PatientErasedSubscriber struct {
	bus *command.Bus
}

func NewPatientErasedSubscriber(bus *command.Bus) *PatientErasedSubscriber {
	return &PatientErasedSubscriber{bus: bus}
}

func (s *PatientErasedSubscriber) Handle(msg *message.Message) error {
	ctx := msg.Context()
	meta, err := parseContractMetadata(msg, events.PatientErasedType)
	if err != nil {
		return err
	}
	var contract events.PatientErasedV1
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientErasedV1: %w", err))
	}
	if contract.PatientId == "" {
		return failure.Permanent(fmt.Errorf("patient erased contract missing patient id"))
	}
	erasedAt, err := contractTimestamp(contract.ErasedAt, "erased_at")
	if err != nil {
		return err
	}
	cmdCtx := cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     meta.TraceID,
		CausationID: meta.EventID,
	})
	err = s.bus.Dispatch(cmdCtx, publiccommands.EraseConsultationPatient{
		PatientID: contract.PatientId,
		ErasedAt:  erasedAt,
	})
	if err != nil {
		if command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return failure.Retryable(err)
	}
	return nil
}
