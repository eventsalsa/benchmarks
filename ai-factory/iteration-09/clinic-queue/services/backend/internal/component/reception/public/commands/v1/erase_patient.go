package commands

import "time"

type ErasePatient struct {
	PatientID string
	ErasedAt  time.Time
}
