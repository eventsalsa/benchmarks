package cqrs

import (
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"github.com/jackc/pgx/v5"
)

func patronStateConfig(deps Dependencies) persistence.StateAdapterConfig[domain.PatronState] {
	return stateConfig(
		deps,
		func(tx pgx.Tx) cqrspersistence.StateRepository[domain.PatronState] {
			return persistence.NewPatronRepository(tx, deps.Crypto)
		},
		domain.InitialPatron,
		domain.EvolvePatron,
	)
}
