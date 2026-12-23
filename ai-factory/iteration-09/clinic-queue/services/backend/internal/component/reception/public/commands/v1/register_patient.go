package commands

import "time"

type RegisterPatient struct {
	PatientID    string
	FullName     string
	DateOfBirth  string
	Email        string
	Phone        string
	RegisteredAt time.Time
}
