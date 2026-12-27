package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/envelope"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// PatientRegisteredSubscriber handles reception.integration.patient_registered.v1.
type PatientRegisteredSubscriber struct {
	cmdBus *command.Bus
	env    *envelope.Envelope
}

// NewPatientRegisteredSubscriber constructs PatientRegisteredSubscriber.
func NewPatientRegisteredSubscriber(cmdBus *command.Bus, env *envelope.Envelope) *PatientRegisteredSubscriber {
	return &PatientRegisteredSubscriber{cmdBus: cmdBus, env: env}
}

// Handle verifies canonical headers, opens the stateless SealedPayload with recomputed AAD,
// and dispatches RecordPatientProfile.
func (s *PatientRegisteredSubscriber) Handle(msg *message.Message) ([]*message.Message, error) {
	envHdr, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return nil, failure.Permanent(fmt.Errorf("invalid envelope headers: %w", err))
	}
	if envHdr.Kind != messaging.KindEvent ||
		envHdr.Scope != messaging.ScopeContract ||
		envHdr.Type != recpublic.EventTypePatientRegistered ||
		envHdr.BC != recpublic.BoundedContext ||
		envHdr.ContentType != messaging.ContentTypeProtobuf ||
		envHdr.Encryption != messaging.EncryptionNone {
		return nil, failure.Permanent(fmt.Errorf("unexpected envelope metadata for patient_registered"))
	}

	var contract receventsv1.PatientRegistered
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return nil, failure.Permanent(fmt.Errorf("unmarshal patient_registered: %w", err))
	}
	if contract.GetEventId() == "" || contract.GetEventId() != envHdr.EventID {
		return nil, failure.Permanent(fmt.Errorf("event_id header/payload mismatch"))
	}

	pii, err := conmsg.OpenPatientRegisteredSeal(msg.Context(), s.env, &contract)
	if err != nil {
		return nil, err
	}

	recordedAt := time.Now().UTC()
	if contract.GetRegisteredAt() != nil {
		recordedAt = contract.GetRegisteredAt().AsTime().UTC()
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     envHdr.TraceID,
		CausationID: envHdr.EventID,
	})
	err = s.cmdBus.Dispatch(ctx, domain.RecordPatientProfile{
		PatientID:   contract.GetPatientId(),
		FullName:    pii.GetFullName(),
		DateOfBirth: pii.GetDateOfBirth(),
		RecordedAt:  recordedAt,
	})
	if err != nil && command.IsRejected(err) {
		return nil, failure.Permanent(err)
	}
	return nil, err
}
