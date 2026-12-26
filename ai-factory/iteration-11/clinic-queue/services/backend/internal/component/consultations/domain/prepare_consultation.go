package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// PrepareConsultationCmd is a policy-only command preparing a consultation when a patient is called.
type PrepareConsultationCmd struct {
	ConsultationID uuid.UUID
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	Room           string
	PreparedAt     time.Time
}

// DecidePrepareConsultation validates and emits ConsultationPrepared (idempotent if already prepared).
func DecidePrepareConsultation(s ConsultationState, cmd PrepareConsultationCmd) ([]any, error) {
	if s.Status != ConsultationStatusNone {
		return nil, nil
	}
	room := strings.TrimSpace(cmd.Room)
	if cmd.ConsultationID == uuid.Nil() || cmd.EntryID == uuid.Nil() || cmd.PatientID == uuid.Nil() || room == "" {
		return nil, ErrInvalidConsultationInput
	}
	return []any{
		eventsv1.ConsultationPrepared{
			ConsultationID: cmd.ConsultationID,
			EntryID:        cmd.EntryID,
			PatientID:      cmd.PatientID,
			Room:           room,
			PreparedAt:     cmd.PreparedAt.UTC(),
		},
	}, nil
}
