package cqrs

import (
	"eventsalsa.dev/cqrs/query"

	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
)

func RegisterQueries(bus *query.Bus, bundle *conspersistence.Bundle) error {
	registrations := []error{
		query.Register[publicqueries.GetConsultation, publicqueries.ConsultationView](bus, NewGetConsultationHandler(bundle)),
		query.Register[publicqueries.ListPatientConsultations, []publicqueries.ConsultationSummaryView](bus, NewListPatientConsultationsHandler(bundle)),
		query.Register[publicqueries.GetConsultationPatient, publicqueries.ConsultationPatientView](bus, NewGetConsultationPatientHandler(bundle)),
		query.Register[publicqueries.GetFollowUp, publicqueries.FollowUpView](bus, NewGetFollowUpHandler(bundle)),
		query.Register[publicqueries.ListPatientFollowUps, []publicqueries.FollowUpView](bus, NewListPatientFollowUpsHandler(bundle)),
	}
	for _, err := range registrations {
		if err != nil {
			return err
		}
	}
	return nil
}
