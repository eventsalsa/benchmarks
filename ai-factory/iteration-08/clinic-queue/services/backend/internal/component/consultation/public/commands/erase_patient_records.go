package commands

import "time"

// ErasePatientRecords is the published command to crypto-shred a patient's consultation data.
type ErasePatientRecords struct {
	PatientID string
	ErasedAt  time.Time
}
