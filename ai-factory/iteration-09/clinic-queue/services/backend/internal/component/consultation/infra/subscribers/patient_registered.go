package subscribers

import (
	"errors"
	"fmt"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
	publicerrors "clinicqueue.dev/backend/internal/component/consultation/public/errors"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

type PatientRegisteredSubscriber struct {
	bus     *command.Bus
	transit *envelope.Envelope
}

func NewPatientRegisteredSubscriber(bus *command.Bus, transit *envelope.Envelope) *PatientRegisteredSubscriber {
	return &PatientRegisteredSubscriber{bus: bus, transit: transit}
}

func (s *PatientRegisteredSubscriber) Handle(msg *message.Message) error {
	ctx := msg.Context()
	meta, err := parseContractMetadata(msg, events.PatientRegisteredType)
	if err != nil {
		return err
	}
	var contract events.PatientRegisteredV1
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientRegisteredV1: %w", err))
	}
	if contract.PatientId == "" || contract.Profile == nil {
		return failure.Permanent(fmt.Errorf("patient registered contract missing patient id or profile"))
	}
	registeredAt, err := contractTimestamp(contract.RegisteredAt, "registered_at")
	if err != nil {
		return err
	}
	if contract.Profile.Algorithm != events.SealedAlgorithmAESGCM {
		return failure.Permanent(fmt.Errorf("disallowed sealed payload algorithm %q", contract.Profile.Algorithm))
	}
	if contract.Profile.KekId == "" || len(contract.Profile.WrappedDek) == 0 || len(contract.Profile.Ciphertext) == 0 {
		return failure.Permanent(fmt.Errorf("incomplete sealed payload"))
	}
	aad, err := messaging.BuildAAD(meta.EventID, events.PatientRegisteredType, events.ProducerBC)
	if err != nil {
		return failure.Permanent(fmt.Errorf("build contract aad: %w", err))
	}
	plaintext, err := s.transit.Open(ctx, envelope.SealedBlob{
		KEKID:      contract.Profile.KekId,
		WrappedDEK: contract.Profile.WrappedDek,
		Ciphertext: contract.Profile.Ciphertext,
	}, aad)
	if err != nil {
		if errors.Is(err, encryption.ErrDecryption) ||
			errors.Is(err, encryption.ErrInvalidKeySize) ||
			errors.Is(err, encryption.ErrInvalidConfig) ||
			errors.Is(err, encryption.ErrKeyNotFound) {
			return failure.Permanent(fmt.Errorf("open sealed patient profile: %w", err))
		}
		return failure.Retryable(fmt.Errorf("open sealed patient profile: %w", err))
	}
	var profile events.PatientProfileV1
	if err := proto.Unmarshal(plaintext, &profile); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientProfileV1: %w", err))
	}
	cmdCtx := cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     meta.TraceID,
		CausationID: meta.EventID,
	})
	err = s.bus.Dispatch(cmdCtx, publiccommands.RegisterConsultationPatient{
		PatientID:   contract.PatientId,
		FullName:    profile.FullName,
		DateOfBirth: profile.DateOfBirth,
		Email:       profile.Email,
		Phone:       profile.Phone,
		SyncedAt:    registeredAt,
	})
	if err != nil {
		if command.IsRejected(err) {
			if errors.Is(err, publicerrors.ErrConsultationPatientErased) {
				return nil
			}
			return failure.Permanent(err)
		}
		return failure.Retryable(err)
	}
	return nil
}
