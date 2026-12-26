package queries

import (
	"time"
	"uuid"
)

type GetPatientV1 struct {
	PatientID uuid.UUID
}

type PatientDTO struct {
	PatientID    uuid.UUID
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	Erased       bool
	RegisteredAt time.Time
	ErasedAt     *time.Time
}

type GetQueueEntryV1 struct {
	EntryID uuid.UUID
}

type ListQueueV1 struct{}

type QueueEntryDTO struct {
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	QueueNumber    string
	TriageReason   string
	Priority       string
	Status         string
	Room           string
	ConsultationID string
	CancelReason   string
	CheckedInAt    time.Time
	CalledAt       *time.Time
	CompletedAt    *time.Time
}

type GetKioskCredentialV1 struct {
	CredentialID uuid.UUID
}

type VerifyKioskTokenV1 struct {
	Secret string
}

type KioskCredentialDTO struct {
	CredentialID uuid.UUID
	KioskLabel   string
	KeyVersion   int64
	Revoked      bool
	RevokeReason string
	IssuedAt     time.Time
	RotatedAt    *time.Time
	RevokedAt    *time.Time
}

type GetFollowUpV1 struct {
	FollowUpID uuid.UUID
}

type ListFollowUpsV1 struct {
	PatientID *uuid.UUID
}

type FollowUpDTO struct {
	FollowUpID   uuid.UUID
	PatientID    uuid.UUID
	ScheduledFor time.Time
	Reason       string
	Status       string
	CancelReason string
	CreatedAt    time.Time
	CancelledAt  *time.Time
}
