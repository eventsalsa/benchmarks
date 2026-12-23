package cqrs

import (
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

func kioskCredentialAdapter(bundle *recpersistence.Bundle) persistence.Adapter[domain.KioskCredentialState, any] {
	return persistence.FromEventRepository[domain.KioskCredentialState, any](bundle.KioskCredentials, persistence.Decider[domain.KioskCredentialState, any]{
		Initial: domain.InitialKioskCredentialState,
		Evolve:  domain.EvolveKioskCredential,
	})
}
