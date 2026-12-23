package cqrs

import (
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"github.com/jackc/pgx/v5"
)

func copyStateConfig(deps Dependencies) persistence.StateAdapterConfig[domain.CopyState] {
	return stateConfig(
		deps,
		func(tx pgx.Tx) cqrspersistence.StateRepository[domain.CopyState] {
			return persistence.NewCopyRepository(tx)
		},
		domain.InitialCopy,
		domain.EvolveCopy,
	)
}
