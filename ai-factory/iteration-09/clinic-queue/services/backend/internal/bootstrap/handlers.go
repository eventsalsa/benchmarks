package bootstrap

import (
	conscqrs "clinicqueue.dev/backend/internal/component/consultation/infra/cqrs"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	reccqrs "clinicqueue.dev/backend/internal/component/reception/infra/cqrs"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

func registerBusHandlers(
	buses *busSet,
	receptionStore *recpersistence.Bundle,
	consultStore *conspersistence.Bundle,
	crypto *cryptoStack,
) error {
	if err := reccqrs.RegisterHandlers(buses.receptionCommands, receptionStore, crypto.receptionKeyring); err != nil {
		return err
	}
	if err := reccqrs.RegisterQueries(buses.receptionQueries, receptionStore); err != nil {
		return err
	}
	if err := conscqrs.RegisterHandlers(buses.consultationCommands, consultStore, crypto.consultationKeyring); err != nil {
		return err
	}
	if err := conscqrs.RegisterQueries(buses.consultationQueries, consultStore); err != nil {
		return err
	}
	return nil
}
