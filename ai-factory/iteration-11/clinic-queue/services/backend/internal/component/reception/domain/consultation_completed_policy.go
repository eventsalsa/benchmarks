package domain

import (
	"time"
	"uuid"
)

// ConsultationCompletedNotice is the translated inbound notice for ConsultationCompletedPolicy.
type ConsultationCompletedNotice struct {
	EntryID     uuid.UUID
	CompletedAt time.Time
}

// OnConsultationCompleted maps the inbound notice to a CompleteQueueEntryCmd.
func OnConsultationCompleted(n ConsultationCompletedNotice) []CompleteQueueEntryCmd {
	if n.EntryID == uuid.Nil() {
		return nil
	}
	return []CompleteQueueEntryCmd{{
		EntryID:     n.EntryID,
		CompletedAt: n.CompletedAt.UTC(),
	}}
}
