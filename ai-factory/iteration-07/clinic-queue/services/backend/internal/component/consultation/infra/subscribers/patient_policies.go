package subscribers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	consultationpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
	receptionpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

// ErrInvalidContract marks malformed integration contract messages as permanent poison candidates.
var ErrInvalidContract = errors.New("consultation: invalid integration contract")

// DB is the read interface used to list consultations for patient erasure redaction.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// InboundSubscriber translates reception integration contracts into consultation policy commands.
type InboundSubscriber struct {
	bus *command.Bus
	db  DB
}

func NewInboundSubscriber(bus *command.Bus, db DB) *InboundSubscriber {
	return &InboundSubscriber{bus: bus, db: db}
}

// Register mounts the patient called and patient erased inbound ACL handlers on router.
func (s *InboundSubscriber) Register(router *message.Router, subscriber message.Subscriber) {
	router.AddNoPublisherHandler(
		"consultation-patient-called",
		receptionpb.TopicPatientCalled,
		subscriber,
		s.HandlePatientCalled,
	)
	router.AddNoPublisherHandler(
		"consultation-patient-erased",
		receptionpb.TopicPatientErased,
		subscriber,
		s.HandlePatientErased,
	)
}

func (s *InboundSubscriber) HandlePatientCalled(msg *message.Message) error {
	event := &receptionpb.PatientCalledIntegrationEvent{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidContract, err)
	}
	entryID := strings.TrimSpace(event.GetEntryId())
	patientID := strings.TrimSpace(event.GetPatientId())
	room := strings.TrimSpace(event.GetRoom())
	if entryID == "" || patientID == "" || room == "" {
		return fmt.Errorf("%w: patient called event is missing required fields", ErrInvalidContract)
	}
	openedAt := tsOrNow(event.GetCalledAt())
	cmd := &consultationpb.OpenConsultation{
		ConsultationId: "consultation-" + entryID,
		EntryId:        entryID,
		PatientId:      patientID,
		Room:           room,
		OpenedAt:       openedAt,
	}
	err := s.bus.Dispatch(policyContext(msg), cmd)
	if err != nil && command.IsRejected(err) {
		return nil
	}
	return err
}

func (s *InboundSubscriber) HandlePatientErased(msg *message.Message) error {
	event := &receptionpb.PatientErasedIntegrationEvent{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidContract, err)
	}
	patientID := strings.TrimSpace(event.GetPatientId())
	if patientID == "" {
		return fmt.Errorf("%w: patient erased event is missing patient_id", ErrInvalidContract)
	}
	rows, err := s.db.Query(policyContext(msg), `
		SELECT consultation_id
		FROM consultation.consultation_summaries
		WHERE patient_id = $1 AND redacted = FALSE
		ORDER BY consultation_id`, patientID)
	if err != nil {
		return err
	}
	var consultationIDs []string
	for rows.Next() {
		var consultationID string
		if scanErr := rows.Scan(&consultationID); scanErr != nil {
			rows.Close()
			return scanErr
		}
		consultationIDs = append(consultationIDs, consultationID)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return rowsErr
	}
	erasedAt := tsOrNow(event.GetErasedAt())
	for _, consultationID := range consultationIDs {
		cmd := &consultationpb.RedactPatientConsultation{
			ConsultationId: consultationID,
			PatientId:      patientID,
			ErasedAt:       erasedAt,
		}
		if dispatchErr := s.bus.Dispatch(policyContext(msg), cmd); dispatchErr != nil && !command.IsRejected(dispatchErr) {
			return dispatchErr
		}
	}
	return nil
}

func policyContext(msg *message.Message) context.Context {
	base := msg.Context()
	if base == nil {
		base = context.Background()
	}
	observability := cqrs.Observability{
		TraceID:     msg.Metadata.Get("trace_id"),
		CausationID: msg.Metadata.Get("event_id"),
	}
	return cqrs.WithObservability(base, observability)
}

func tsOrNow(ts *timestamppb.Timestamp) *timestamppb.Timestamp {
	if ts == nil || !ts.IsValid() {
		return timestamppb.Now()
	}
	return ts
}
