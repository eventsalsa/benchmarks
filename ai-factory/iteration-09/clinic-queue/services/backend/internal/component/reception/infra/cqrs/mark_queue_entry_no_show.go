package cqrs

import (
	"strings"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

func NewMarkQueueEntryNoShowHandler(bundle *recpersistence.Bundle) command.Handler[publiccommands.MarkQueueEntryNoShow] {
	inner := persistence.MustNewCommandHandler[domain.QueueEntryState, any, domain.MarkQueueEntryNoShow](
		queueEntryAdapter(bundle),
		func(c domain.MarkQueueEntryNoShow) string { return strings.TrimSpace(c.QueueEntryID) },
		domain.DecideMarkQueueEntryNoShow,
	)
	return &translatedHandler[publiccommands.MarkQueueEntryNoShow, domain.MarkQueueEntryNoShow]{
		toDomain: func(c publiccommands.MarkQueueEntryNoShow) domain.MarkQueueEntryNoShow {
			return domain.MarkQueueEntryNoShow{QueueEntryID: c.QueueEntryID, MarkedAt: c.MarkedAt}
		},
		inner: inner,
	}
}
