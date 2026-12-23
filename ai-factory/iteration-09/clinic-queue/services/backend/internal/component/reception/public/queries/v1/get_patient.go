package queries

import "time"

type GetPatient struct {
	PatientID string
}

type PatientView struct {
	PatientID    string
	Status       string
	FullName     string
	DateOfBirth  string
	Email        string
	Phone        string
	RegisteredAt time.Time
	ErasedAt     *time.Time
}
