package subscribers

import (
	"fmt"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"clinic-queue/backend/internal/component/consultation/infra/messaging"
	pubcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

// PatientErasedSubscriber is the Inbound ACL translating PatientErasedV1 into ErasePatientRecords.
type PatientErasedSubscriber struct {
	Bus *command.Bus
}

// HandleMessage decodes PatientErasedV1 and dispatches consultation erasure.
func (s *PatientErasedSubscriber) HandleMessage(msg *message.Message) error {
	var contract publicevents.PatientErasedV1
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal PatientErasedV1: %w", err))
	}
	if contract.EventId == "" || contract.PatientId == "" {
		return failure.Permanent(fmt.Errorf("PatientErasedV1 is missing routing identifiers"))
	}
	outer, err := messaging.ParseOuterMetadata(msg.Metadata)
	if err != nil {
		return failure.Permanent(err)
	}
	if err := messaging.ValidateContractMetadata(
		outer,
		publicevents.ContractTypePatientErasedV1,
		contract.EventId,
	); err != nil {
		return failure.Permanent(err)
	}
	erasedAt := time.Now().UTC()
	if contract.ErasedAt != nil && contract.ErasedAt.IsValid() {
		erasedAt = contract.ErasedAt.AsTime().UTC()
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     outer.TraceID,
		CausationID: contract.EventId,
	})
	cmd := pubcommands.ErasePatientRecords{
		PatientID: contract.PatientId,
		ErasedAt:  erasedAt,
	}
	if err := s.Bus.Dispatch(ctx, cmd); err != nil {
		return err
	}
	return nil
}
