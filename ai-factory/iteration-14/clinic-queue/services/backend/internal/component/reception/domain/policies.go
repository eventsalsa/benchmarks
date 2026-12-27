package domain

import "time"

// ReferralRequestedNotice is the local ACL translation of consultations.integration.referral_requested.v1.
type ReferralRequestedNotice struct {
	QueueEntryID      string
	PatientID         string
	ConsultationID    string
	ReferralSpecialty string
	RequestedAt       time.Time
}

// ReferralTrackingPolicy maps a ReferralRequestedNotice to RecordSpecialistReferral.
func ReferralTrackingPolicy(n ReferralRequestedNotice) RecordSpecialistReferral {
	return RecordSpecialistReferral(n)
}
