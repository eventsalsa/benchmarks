package domain

import "time"

// PatientCalledNotice is the local ACL translation of reception.integration.patient_called.v1 or v2.
type PatientCalledNotice struct {
	ConsultationID string
	QueueEntryID   string
	PatientID      string
	CalledBy       string
	CalledAt       time.Time
	TriagePriority *string
}

// PatientErasedNotice is the local ACL translation of reception.integration.patient_erased.v1.
type PatientErasedNotice struct {
	PatientID string
	ErasedAt  time.Time
}

// ConsultationIntakePolicy maps a PatientCalledNotice to PrepareConsultation.
func ConsultationIntakePolicy(n PatientCalledNotice) PrepareConsultation {
	return PrepareConsultation(n)
}

// ConsultationErasurePolicy maps a PatientErasedNotice to EraseConsultationPatientData.
func ConsultationErasurePolicy(n PatientErasedNotice) EraseConsultationPatientData {
	return EraseConsultationPatientData(n)
}
