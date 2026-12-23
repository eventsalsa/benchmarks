package cqrs

import (
	"strings"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

func NewCancelQueueEntryHandler(bundle *recpersistence.Bundle) command.Handler[publiccommands.CancelQueueEntry] {
	inner := persistence.MustNewCommandHandler[domain.QueueEntryState, any, domain.CancelQueueEntry](
		queueEntryAdapter(bundle),
		func(c domain.CancelQueueEntry) string { return strings.TrimSpace(c.QueueEntryID) },
		domain.DecideCancelQueueEntry,
	)
	return &translatedHandler[publiccommands.CancelQueueEntry, domain.CancelQueueEntry]{
		toDomain: func(c publiccommands.CancelQueueEntry) domain.CancelQueueEntry {
			return domain.CancelQueueEntry{QueueEntryID: c.QueueEntryID, CancelledAt: c.CancelledAt}
		},
		inner: inner,
	}
}
