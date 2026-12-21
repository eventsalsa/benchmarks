package domain

import v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"

type RedactPatientConsultation struct {
	ConsultationID string
	PatientID      string
	ErasedAt       string
}

func DecideRedactPatientConsultation(state Consultation, cmd RedactPatientConsultation) ([]v1.Event, error) {
	if !state.Opened {
		return nil, ErrUnknownConsultation
	}
	if state.Redacted {
		return nil, nil
	}
	patientID := state.PatientID
	if patientID == "" {
		patientID = cmd.PatientID
	}
	return []v1.Event{
		v1.ConsultationPatientErased{
			ConsultationID: state.ConsultationID,
			PatientID:      patientID,
			ErasedAt:       cmd.ErasedAt,
		},
	}, nil
}
