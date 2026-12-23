package cqrs

import (
	"eventsalsa.dev/cqrs/query"

	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
)

func RegisterQueries(bus *query.Bus, bundle *recpersistence.Bundle) error {
	registrations := []error{
		query.Register[publicqueries.GetPatient, publicqueries.PatientView](bus, NewGetPatientHandler(bundle)),
		query.Register[publicqueries.ListQueueEntries, []publicqueries.QueueEntryView](bus, NewListQueueEntriesHandler(bundle)),
		query.Register[publicqueries.GetKioskCredential, publicqueries.KioskCredentialView](bus, NewGetKioskCredentialHandler(bundle)),
	}
	for _, err := range registrations {
		if err != nil {
			return err
		}
	}
	return nil
}
