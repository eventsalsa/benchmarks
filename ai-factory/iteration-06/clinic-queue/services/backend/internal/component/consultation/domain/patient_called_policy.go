package domain

import "time"

// PatientCalledNotice is the local domain notice translated from the
// reception.integration.patient_called.v1 contract by the Inbound ACL.
type PatientCalledNotice struct {
	ClinicID  string
	VisitID   string
	PatientID string
	Room      string
	CalledAt  time.Time
}

// PatientCalledPolicy maps a called patient notice to an OpenConsultation intent.
// The visit identifier is the deterministic consultation identifier.
func PatientCalledPolicy(notice PatientCalledNotice) OpenConsultation {
	return OpenConsultation{
		ConsultationID: notice.VisitID,
		VisitID:        notice.VisitID,
		PatientID:      notice.PatientID,
		ClinicID:       notice.ClinicID,
		Room:           notice.Room,
		OpenedAt:       notice.CalledAt,
	}
}
