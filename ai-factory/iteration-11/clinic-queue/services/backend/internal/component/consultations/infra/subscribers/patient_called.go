package subscribers

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	receptionv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// PatientCalledHandler consumes reception.integration.patient_called.v1
// and executes PatientCalledPolicy -> PrepareConsultationCmd.
type PatientCalledHandler struct {
	bus *command.Bus
}

// NewPatientCalledHandler constructs PatientCalledHandler.
func NewPatientCalledHandler(bus *command.Bus) *PatientCalledHandler {
	return &PatientCalledHandler{bus: bus}
}

func deterministicConsultationID(entryID uuid.UUID) uuid.UUID {
	sum := sha256.Sum256([]byte("clinic-queue:consultation:" + entryID.String()))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return uuid.UUID(b)
}

// Handle validates metadata fail-closed, translates PatientCalled, and dispatches PrepareConsultationCmd.
func (h *PatientCalledHandler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return fmt.Errorf("invalid patient_called envelope: %w", err)
	}
	if env.BC != "reception" || env.Type != "PatientCalled" || env.EventID == "" {
		return fmt.Errorf("unexpected patient_called metadata: bc=%s type=%s", env.BC, env.Type)
	}
	var pb receptionv1.PatientCalled
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return fmt.Errorf("unmarshal PatientCalled: %w", err)
	}
	entryID, err := uuid.Parse(pb.GetEntryId())
	if err != nil || entryID == uuid.Nil() {
		return fmt.Errorf("invalid entry_id in PatientCalled")
	}
	patientID, err := uuid.Parse(pb.GetPatientId())
	if err != nil || patientID == uuid.Nil() {
		return fmt.Errorf("invalid patient_id in PatientCalled")
	}
	calledAt := time.Now().UTC()
	if pb.GetCalledAt() != nil && pb.GetCalledAt().IsValid() {
		calledAt = pb.GetCalledAt().AsTime().UTC()
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	for _, cmd := range domain.OnPatientCalled(domain.PatientCalledNotice{
		ConsultationID: deterministicConsultationID(entryID),
		EntryID:        entryID,
		PatientID:      patientID,
		Room:           pb.GetRoom(),
		CalledAt:       calledAt,
	}) {
		if err := h.bus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				return nil
			}
			return err
		}
	}
	return nil
}

var _ = context.Background
