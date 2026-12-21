package bootstrap

import (
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

func eventStoreForBC(bc string, inner store.EventStore, options Options) store.EventStore {
	if options.eventStoreDecorator != nil {
		return options.eventStoreDecorator(bc, inner)
	}
	return inner
}

func projectForBC(bc string, inner cqrspostgres.Projection, options Options) cqrspostgres.Projection {
	if options.projectionDecorator != nil {
		return options.projectionDecorator(bc, inner)
	}
	return inner
}
