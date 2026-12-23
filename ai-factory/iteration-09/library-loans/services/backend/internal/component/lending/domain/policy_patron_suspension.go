package domain

import eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"

// PatronSuspensionPolicy maps every LateFeeAssessed event to a suspension evaluation.
func PatronSuspensionPolicy(ev eventsv1.LateFeeAssessed) SuspendPatron {
	return SuspendPatron{
		PatronID:    ev.PatronID,
		SuspendedAt: ev.AssessedAt,
	}
}
