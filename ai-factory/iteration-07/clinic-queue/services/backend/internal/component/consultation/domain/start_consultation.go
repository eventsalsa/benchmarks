package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type StartConsultation struct {
	ConsultationID string
	ClinicianID    string
	BillingRef     string
	StartedAt      string
}

func DecideStartConsultation(state Consultation, cmd StartConsultation) ([]v1.Event, error) {
	if !state.Opened {
		return nil, ErrUnknownConsultation
	}
	if state.Redacted {
		return nil, ErrConsultationRedacted
	}
	if state.Completed {
		return nil, ErrConsultationCompleted
	}
	if state.Started {
		return nil, nil
	}
	clinicianID := strings.TrimSpace(cmd.ClinicianID)
	billingRef := strings.TrimSpace(cmd.BillingRef)
	if clinicianID == "" || billingRef == "" {
		return nil, ErrInvalidBillingReference
	}
	return []v1.Event{
		v1.ConsultationStarted{
			ConsultationID: state.ConsultationID,
			PatientID:      state.PatientID,
			ClinicianID:    clinicianID,
			BillingRef:     billingRef,
			StartedAt:      cmd.StartedAt,
		},
	}, nil
}
