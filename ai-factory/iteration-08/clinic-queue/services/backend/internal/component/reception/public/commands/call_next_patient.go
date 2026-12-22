package commands

import "time"

// CallNextPatient is the published command to call a checked-in patient into a room.
type CallNextPatient struct {
	QueueEntryID string
	PatientID    string
	Room         string
	DisplayName  string
	CalledAt     time.Time
}
