package subscribers

import (
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	receptionv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// PatientErasedHandler consumes reception.integration.patient_erased.v1
// and executes PatientErasedPolicy -> EraseConsultationPatientDataCmd for every consultation of that patient.
type PatientErasedHandler struct {
	pool *pgxpool.Pool
	bus  *command.Bus
}

// NewPatientErasedHandler constructs PatientErasedHandler.
func NewPatientErasedHandler(pool *pgxpool.Pool, bus *command.Bus) *PatientErasedHandler {
	return &PatientErasedHandler{pool: pool, bus: bus}
}

// Handle validates metadata fail-closed and dispatches erasure commands for each consultation of the erased patient.
func (h *PatientErasedHandler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return fmt.Errorf("invalid patient_erased envelope: %w", err)
	}
	if env.BC != "reception" || env.Type != "PatientErased" || env.EventID == "" {
		return fmt.Errorf("unexpected patient_erased metadata: bc=%s type=%s", env.BC, env.Type)
	}
	var pb receptionv1.PatientErased
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return fmt.Errorf("unmarshal PatientErased: %w", err)
	}
	patientID, err := uuid.Parse(pb.GetPatientId())
	if err != nil || patientID == uuid.Nil() {
		return fmt.Errorf("invalid patient_id in PatientErased")
	}
	erasedAt := time.Now().UTC()
	if pb.GetErasedAt() != nil && pb.GetErasedAt().IsValid() {
		erasedAt = pb.GetErasedAt().AsTime().UTC()
	}

	rows, err := h.pool.Query(msg.Context(), `
		SELECT consultation_id::text
		FROM consultations.patient_consultation_index
		WHERE patient_id = $1 AND erased = FALSE
	`, patientID)
	if err != nil {
		return err
	}
	var cids []uuid.UUID
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return err
		}
		if id, err := uuid.Parse(s); err == nil {
			cids = append(cids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	for _, cmd := range domain.OnPatientErased(domain.PatientErasedNotice{
		PatientID:       patientID,
		ConsultationIDs: cids,
		ErasedAt:        erasedAt,
	}) {
		if err := h.bus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				continue
			}
			return err
		}
	}
	return nil
}
