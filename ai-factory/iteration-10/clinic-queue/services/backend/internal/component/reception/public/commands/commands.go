package commands

import (
	"time"
	"uuid"
)

type RegisterPatientV1 struct {
	PatientID    uuid.UUID
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	RegisteredAt time.Time
}

type ErasePatientV1 struct {
	PatientID uuid.UUID
	Reason    string
	ErasedAt  time.Time
}

type CheckInPatientV1 struct {
	EntryID      uuid.UUID
	PatientID    uuid.UUID
	QueueNumber  string
	TriageReason string
	Priority     string
	CheckedInAt  time.Time
}

type CallPatientV1 struct {
	EntryID  uuid.UUID
	Room     string
	CalledAt time.Time
}

type CancelQueueEntryV1 struct {
	EntryID     uuid.UUID
	Reason      string
	CancelledAt time.Time
}

type MarkNoShowV1 struct {
	EntryID  uuid.UUID
	MarkedAt time.Time
}

type CompleteQueueEntryV1 struct {
	EntryID        uuid.UUID
	ConsultationID uuid.UUID
	CompletedAt    time.Time
}

type IssueKioskCredentialV1 struct {
	CredentialID   uuid.UUID
	KioskLabel     string
	SecretMaterial string
	IssuedAt       time.Time
}

type RotateKioskCredentialV1 struct {
	CredentialID   uuid.UUID
	SecretMaterial string
	RotatedAt      time.Time
}

type RevokeKioskCredentialV1 struct {
	CredentialID uuid.UUID
	Reason       string
	RevokedAt    time.Time
}

type ScheduleFollowUpV1 struct {
	FollowUpID   uuid.UUID
	PatientID    uuid.UUID
	ScheduledFor time.Time
	Reason       string
	CreatedAt    time.Time
}

type CancelFollowUpV1 struct {
	FollowUpID  uuid.UUID
	Reason      string
	CancelledAt time.Time
}
