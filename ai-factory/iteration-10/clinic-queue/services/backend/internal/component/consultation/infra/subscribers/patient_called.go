package subscribers

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"github.com/clinic-queue/backend/internal/component/consultation/public"
	"github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
)

// NewPatientCalledHandler translates reception.integration.patient_called.v1 into OpenConsultationV1.
func NewPatientCalledHandler(cmdBus *command.Bus, transitEnv *envelope.Envelope) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		ctx := msg.Context()
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return failure.Permanent(fmt.Errorf("patient_called: invalid envelope: %w", err))
		}
		if env.Type != receptionEvents.TopicPatientCalledV1 || env.BC != receptionEvents.BoundedContext {
			return failure.Permanent(fmt.Errorf("patient_called: unexpected routing metadata type=%s bc=%s", env.Type, env.BC))
		}

		var contract receptionEvents.PatientCalledV1
		if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
			return failure.Permanent(fmt.Errorf("patient_called: unmarshal proto: %w", err))
		}
		if contract.SensitiveData == nil {
			return failure.Permanent(errors.New("patient_called: missing sensitive_data"))
		}
		if contract.SensitiveData.Algorithm != receptionEvents.AlgorithmAES256GCM {
			return failure.Permanent(fmt.Errorf("patient_called: disallowed algorithm %q", contract.SensitiveData.Algorithm))
		}
		if contract.EventId == "" || contract.EventId != env.EventID {
			return failure.Permanent(fmt.Errorf("patient_called: event_id mismatch payload=%q meta=%q", contract.EventId, env.EventID))
		}

		aad, err := messaging.BuildAAD(contract.EventId, receptionEvents.TopicPatientCalledV1, receptionEvents.BoundedContext)
		if err != nil {
			return failure.Permanent(err)
		}
		pt, err := transitEnv.Open(ctx, envelope.SealedBlob{
			KEKID:      contract.SensitiveData.KekId,
			WrappedDEK: contract.SensitiveData.WrappedDek,
			Ciphertext: contract.SensitiveData.Ciphertext,
		}, aad)
		if err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) {
				return failure.Permanent(fmt.Errorf("patient_called: missing transit key: %w", err))
			}
			return failure.Permanent(fmt.Errorf("patient_called: decrypt failed: %w", err))
		}

		var sensitive receptionEvents.PatientCalledSensitiveV1
		if err := json.Unmarshal(pt, &sensitive); err != nil {
			return failure.Permanent(fmt.Errorf("patient_called: unmarshal sensitive payload: %w", err))
		}

		entryID, err := uuid.Parse(contract.EntryId)
		if err != nil {
			return failure.Permanent(err)
		}
		patientID, err := uuid.Parse(contract.PatientId)
		if err != nil {
			return failure.Permanent(err)
		}
		calledAt := time.Now().UTC()
		if contract.CalledAt != nil && contract.CalledAt.IsValid() {
			calledAt = contract.CalledAt.AsTime().UTC()
		}

		// Deterministic consultation ID per queue entry ensures idempotent replay handling.
		consultationID := deterministicUUID("consultation:" + entryID.String())

		ctx = cqrs.WithObservability(ctx, cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		err = cmdBus.Dispatch(ctx, commands.OpenConsultationV1{
			ConsultationID: consultationID,
			EntryID:        entryID,
			PatientID:      patientID,
			Room:           contract.Room,
			TriageReason:   sensitive.TriageReason,
			OpenedAt:       calledAt,
		})
		if errors.Is(err, public.ErrPatientErased) {
			// Late event for an already erased patient: ack and discard cleanly.
			return nil
		}
		if err != nil && command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
}

func deterministicUUID(seed string) uuid.UUID {
	sum := sha256.Sum256([]byte(seed))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return uuid.UUID(b)
}
