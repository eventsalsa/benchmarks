package subscribers

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
)

// ConsultationFinder returns non-erased consultation IDs belonging to a patient.
type ConsultationFinder func(ctx context.Context, patientID uuid.UUID) ([]uuid.UUID, error)

// NewPatientErasedHandler translates reception.integration.patient_erased.v1 into:
//  1. DestroyPatientKeyV1 (under per-patient advisory lock so no concurrent OpenConsultation can commit after),
//  2. Lookup of remaining non-erased consultation IDs (direct read lookup, no query.Bus),
//  3. Per-consultation EraseConsultationDataV1 commands.
func NewPatientErasedHandler(cmdBus *command.Bus, findConsultations ConsultationFinder) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		ctx := msg.Context()
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return failure.Permanent(fmt.Errorf("patient_erased: invalid envelope: %w", err))
		}
		if env.Type != receptionEvents.TopicPatientErasedV1 || env.BC != receptionEvents.BoundedContext {
			return failure.Permanent(fmt.Errorf("patient_erased: unexpected routing metadata type=%s bc=%s", env.Type, env.BC))
		}

		var contract receptionEvents.PatientErasedV1
		if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
			return failure.Permanent(fmt.Errorf("patient_erased: unmarshal proto: %w", err))
		}
		if contract.EventId == "" || contract.EventId != env.EventID {
			return failure.Permanent(fmt.Errorf("patient_erased: event_id mismatch payload=%q meta=%q", contract.EventId, env.EventID))
		}
		patientID, err := uuid.Parse(contract.PatientId)
		if err != nil {
			return failure.Permanent(err)
		}
		erasedAt := time.Now().UTC()
		if contract.ErasedAt != nil && contract.ErasedAt.IsValid() {
			erasedAt = contract.ErasedAt.AsTime().UTC()
		}

		ctx = cqrs.WithObservability(ctx, cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})

		// Step 1: Destroy patient DEK & record tombstone first under advisory lock so no new
		// OpenConsultation transaction can commit after this point.
		err = cmdBus.Dispatch(ctx, commands.DestroyPatientKeyV1{
			PatientID: patientID,
		})
		if err != nil && command.IsRejected(err) {
			return failure.Permanent(err)
		}
		if err != nil {
			return err
		}

		// Step 2: Find every previously committed non-erased consultation for this patient.
		cids, err := findConsultations(ctx, patientID)
		if err != nil {
			return err
		}

		// Step 3: Erase each consultation aggregate independently.
		for _, cid := range cids {
			err := cmdBus.Dispatch(ctx, commands.EraseConsultationDataV1{
				ConsultationID: cid,
				Reason:         contract.Reason,
				ErasedAt:       erasedAt,
			})
			if err != nil && command.IsRejected(err) {
				return failure.Permanent(err)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
}
