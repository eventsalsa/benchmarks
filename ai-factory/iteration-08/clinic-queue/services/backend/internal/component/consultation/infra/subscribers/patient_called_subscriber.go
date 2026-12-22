package subscribers

import (
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"clinic-queue/backend/internal/component/consultation/infra/messaging"
	pubcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

// PatientCalledSubscriber is the Inbound ACL translating PatientCalledV1 into StartConsultation.
type PatientCalledSubscriber struct {
	Envelope *envelope.Envelope
	Bus      *command.Bus
}

// HandleMessage decodes, decrypts, validates, and dispatches PatientCalledV1.
func (s *PatientCalledSubscriber) HandleMessage(msg *message.Message) error {
	var contract publicevents.PatientCalledV1
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal PatientCalledV1: %w", err))
	}
	if contract.EventId == "" || contract.QueueEntryId == "" || contract.PatientId == "" {
		return failure.Permanent(fmt.Errorf("PatientCalledV1 is missing routing identifiers"))
	}
	outer, err := messaging.ParseOuterMetadata(msg.Metadata)
	if err != nil {
		return failure.Permanent(err)
	}
	if err := messaging.ValidateContractMetadata(
		outer,
		publicevents.ContractTypePatientCalledV1,
		contract.EventId,
	); err != nil {
		return failure.Permanent(err)
	}
	aad, err := messaging.BuildReceptionAAD(contract.EventId, publicevents.ContractTypePatientCalledV1)
	if err != nil {
		return failure.Permanent(fmt.Errorf("build PatientCalledV1 AAD: %w", err))
	}
	sealedBytes, err := messaging.OpenSealedPayload(msg.Context(), s.Envelope, contract.SealedPayload, aad)
	if err != nil {
		return classifySealedPayloadError(err)
	}
	var payload publicevents.PatientCalledPayloadV1
	if err := proto.Unmarshal(sealedBytes, &payload); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal PatientCalledPayloadV1: %w", err))
	}
	startedAt := time.Now().UTC()
	if contract.CalledAt != nil && contract.CalledAt.IsValid() {
		startedAt = contract.CalledAt.AsTime().UTC()
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     outer.TraceID,
		CausationID: contract.EventId,
	})
	cmd := pubcommands.StartConsultation{
		ConsultationID:     contract.QueueEntryId,
		PatientID:          contract.PatientId,
		Room:               contract.Room,
		PatientDisplayName: payload.DisplayName,
		StartedAt:          startedAt,
	}
	if err := s.Bus.Dispatch(ctx, cmd); err != nil {
		return err
	}
	return nil
}

// classifySealedPayloadError marks malformed/allowlist/AEAD/AAD failures permanent
// while leaving transient keyring/KMS failures retryable.
func classifySealedPayloadError(err error) error {
	wrapped := fmt.Errorf("open PatientCalledV1 sealed payload: %w", err)
	if errors.Is(err, messaging.ErrMalformedSealedPayload) ||
		errors.Is(err, messaging.ErrUnsupportedAlgorithm) ||
		errors.Is(err, encryption.ErrDecryption) ||
		errors.Is(err, encryption.ErrInvalidConfig) {
		return failure.Permanent(wrapped)
	}
	return wrapped
}
