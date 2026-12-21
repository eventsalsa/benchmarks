// Package subscribers implements consultation's inbound Watermill handlers.
package subscribers

import (
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	"clinicqueue/internal/component/consultation/domain"
	receptionevents "clinicqueue/internal/component/reception/public/events"
)

// PatientCalledSubscriber is the PatientCalled Inbound ACL: it translates the
// reception.integration.patient_called.v1 contract into an OpenConsultation command.
type PatientCalledSubscriber struct {
	bus *command.Bus
}

// NewPatientCalledSubscriber constructs the consultation inbound subscriber.
func NewPatientCalledSubscriber(bus *command.Bus) *PatientCalledSubscriber {
	if bus == nil {
		panic("consultation subscribers: command bus is required")
	}
	return &PatientCalledSubscriber{bus: bus}
}

// Handle consumes one Watermill message carrying *PatientCalledV1.
func (s *PatientCalledSubscriber) Handle(msg *message.Message) error {
	var contract receptionevents.PatientCalledV1
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientCalledV1: %w", err))
	}
	clinicID, err := canonicalUUID(contract.GetClinicId())
	if err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientCalledV1: clinic_id: %w", err))
	}
	visitID, err := canonicalUUID(contract.GetVisitId())
	if err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientCalledV1: visit_id: %w", err))
	}
	patientID, err := canonicalUUID(contract.GetPatientId())
	if err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientCalledV1: patient_id: %w", err))
	}

	calledAt := time.Now().UTC()
	if ts := contract.GetCalledAt(); ts != nil && ts.IsValid() {
		if t := ts.AsTime(); !t.IsZero() {
			calledAt = t
		}
	}
	notice := domain.PatientCalledNotice{
		ClinicID:  clinicID,
		VisitID:   visitID,
		PatientID: patientID,
		Room:      contract.GetRoom(),
		CalledAt:  calledAt,
	}
	cmd := domain.PatientCalledPolicy(notice)

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     msg.Metadata.Get(receptionevents.MetadataTraceID),
		CausationID: msg.Metadata.Get(receptionevents.MetadataEventID),
		CommandID:   "",
	})
	if err := s.bus.Dispatch(ctx, cmd); err != nil {
		return err
	}
	return nil
}

func canonicalUUID(raw string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}
