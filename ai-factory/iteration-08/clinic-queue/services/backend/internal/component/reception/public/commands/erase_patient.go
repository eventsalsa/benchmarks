package commands

import "time"

// ErasePatient is the published command to crypto-shred a patient's reception data.
type ErasePatient struct {
	PatientID string
	ErasedAt  time.Time
}
